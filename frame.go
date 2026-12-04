package tide

import (
	"io"
	"strconv"
	"strings"
)

// Cell is one terminal cell of a Frame.
//
// Ch is what the cell shows: one grapheme, or "" for a blank. SGR is the
// full escape sequence that styles it, such as "\x1b[1;31m", or "" for the
// default style. Cont marks the right half of a wide character; Flush skips
// it, because the character to its left already covers it.
type Cell struct {
	Ch   string
	SGR  string
	Cont bool
}

// Frame is a full-screen grid of cells that an app composes and then draws
// with Flush. Keep the last flushed Frame and pass it to the next Flush, so
// only changed rows are written.
type Frame struct {
	Cols, Rows int
	Cells      []Cell // row-major, Rows*Cols
}

// NewFrame returns a blank frame.
func NewFrame(cols, rows int) *Frame {
	if cols < 0 {
		cols = 0
	}
	if rows < 0 {
		rows = 0
	}
	return &Frame{Cols: cols, Rows: rows, Cells: make([]Cell, cols*rows)}
}

// At returns a pointer to the cell at x, y, or nil outside the frame.
func (f *Frame) At(x, y int) *Cell {
	if x < 0 || y < 0 || x >= f.Cols || y >= f.Rows {
		return nil
	}
	return &f.Cells[y*f.Cols+x]
}

// Set writes one cell. Writes outside the frame are ignored.
func (f *Frame) Set(x, y int, c Cell) {
	if p := f.At(x, y); p != nil {
		*p = c
	}
}

// Fill sets every cell of a rectangle to c.
func (f *Frame) Fill(x, y, w, h int, c Cell) {
	for row := y; row < y+h; row++ {
		for col := x; col < x+w; col++ {
			f.Set(col, row, c)
		}
	}
}

// Text writes s from x, y in one style and returns the column after it. Wide
// runes take two cells, combining marks join the cell before them, and text
// past the right edge is cut off. A wide rune that would not fit is dropped,
// and so are control characters.
func (f *Frame) Text(x, y int, s, sgr string) int {
	last := -1
	for _, r := range s {
		w := runeWidth(r)
		if w == 0 && !isCombining(r) {
			continue // control characters
		}
		if w == 0 {
			if p := f.At(last, y); p != nil {
				p.Ch += string(r)
			}
			continue
		}
		if x+w > f.Cols {
			break
		}
		f.Set(x, y, Cell{Ch: string(r), SGR: sgr})
		if w == 2 {
			f.Set(x+1, y, Cell{SGR: sgr, Cont: true})
		}
		last = x
		x += w
	}
	return x
}

func (f *Frame) rowEqual(o *Frame, y int) bool {
	if o == nil || o.Cols != f.Cols || o.Rows != f.Rows {
		return false
	}
	a := f.Cells[y*f.Cols : (y+1)*f.Cols]
	b := o.Cells[y*f.Cols : (y+1)*f.Cols]
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Flush writes the rows of f that differ from prev, or every row when prev
// is nil or has another size. It moves the cursor and leaves the style reset,
// but does not hide or place the cursor; wrap it in BeginSync and EndSync for
// a tear-free update.
func (f *Frame) Flush(w io.Writer, prev *Frame) error {
	var sb strings.Builder
	for y := 0; y < f.Rows; y++ {
		if f.rowEqual(prev, y) {
			continue
		}
		sb.WriteString("\x1b[")
		sb.WriteString(strconv.Itoa(y + 1))
		sb.WriteString(";1H\x1b[0m")
		cur := ""
		for x := 0; x < f.Cols; x++ {
			c := f.Cells[y*f.Cols+x]
			if c.Cont {
				continue
			}
			if c.SGR != cur {
				sb.WriteString("\x1b[0m")
				sb.WriteString(c.SGR)
				cur = c.SGR
			}
			if c.Ch == "" {
				sb.WriteByte(' ')
			} else {
				sb.WriteString(c.Ch)
			}
		}
		sb.WriteString("\x1b[0m")
	}
	_, err := io.WriteString(w, sb.String())
	return err
}
