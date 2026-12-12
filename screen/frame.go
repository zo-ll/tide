// Package screen composes and draws what a fullscreen app shows: Frame is a
// grid of cells, and Viewport is a scrolled window over lines.
package screen

import (
	"io"
	"strconv"

	"github.com/zo-ll/tide/text"
)

// Cell is one terminal cell of a Frame.
//
// Ch is what the cell shows: one grapheme, or "" for a blank. SGR is the
// full escape sequence that styles it, such as "\x1b[1;31m", or "" for the
// default style. Cont marks the right half of a wide character; Flush skips
// it, because the character to its left already covers it. Link is the URI that
// the terminal opens for the cell, or "". Flush writes it as an OSC 8 hyperlink,
// and leaves out one with other characters than printable ASCII.
type Cell struct {
	Ch   string
	SGR  string
	Link string
	Cont bool
}

// CursorShape is a cursor shape, as the DECSCUSR sequence numbers it.
type CursorShape int

const (
	CursorDefault CursorShape = iota // the terminal's own setting
	CursorBlinkingBlock
	CursorBlock
	CursorBlinkingUnderline
	CursorUnderline
	CursorBlinkingBar
	CursorBar
)

// Cursor is where Flush leaves the terminal cursor, and how it looks.
type Cursor struct {
	Visible bool
	X, Y    int
	Shape   CursorShape
}

// Frame is a full-screen grid of cells that an app composes and then draws
// with Flush. Keep the last flushed Frame and pass it to the next Flush, so
// only changed rows are written.
type Frame struct {
	Cols, Rows int
	Cells      []Cell // row-major, Rows*Cols
	Cursor     Cursor // hidden unless Visible and inside the frame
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
//
// A wide character takes two cells. When a write replaces one of them, the
// other one becomes blank, so no row has a half of a wide character left:
// the terminal would draw the whole character and shift the rest of the
// row.
func (f *Frame) Set(x, y int, c Cell) {
	p := f.At(x, y)
	if p == nil {
		return
	}
	if p.Cont {
		if lead := f.At(x-1, y); lead != nil {
			lead.Ch = ""
		}
	} else if next := f.At(x+1, y); next != nil && next.Cont {
		*next = Cell{SGR: next.SGR}
	}
	*p = c
}

// Fill sets every cell of a rectangle to c.
func (f *Frame) Fill(x, y, w, h int, c Cell) {
	for row := y; row < y+h; row++ {
		for col := x; col < x+w; col++ {
			f.Set(col, row, c)
		}
	}
}

// BoxGlyphs are the characters of a box border, each one cell wide, such as
// "─", "│", "╭", "╮", "╰" and "╯". tide has none of its own: the program gives
// them. An empty glyph draws a blank cell. LeftJoin and RightJoin, such as
// "├" and "┤", end a line across the box; only DrawBox draws one.
type BoxGlyphs struct {
	Horizontal, Vertical                       string
	TopLeft, TopRight, BottomLeft, BottomRight string
	LeftJoin, RightJoin                        string
}

// Box draws a border with glyphs g on the edge of the rectangle at x, y with
// outer size w, h, in style sgr. It leaves the inside as it is. A box
// smaller than 2 by 2 draws nothing.
func (f *Frame) Box(x, y, w, h int, g BoxGlyphs, sgr string) {
	if w < 2 || h < 2 {
		return
	}
	for i := x + 1; i < x+w-1; i++ {
		f.Set(i, y, Cell{Ch: g.Horizontal, SGR: sgr})
		f.Set(i, y+h-1, Cell{Ch: g.Horizontal, SGR: sgr})
	}
	for j := y + 1; j < y+h-1; j++ {
		f.Set(x, j, Cell{Ch: g.Vertical, SGR: sgr})
		f.Set(x+w-1, j, Cell{Ch: g.Vertical, SGR: sgr})
	}
	f.Set(x, y, Cell{Ch: g.TopLeft, SGR: sgr})
	f.Set(x+w-1, y, Cell{Ch: g.TopRight, SGR: sgr})
	f.Set(x, y+h-1, Cell{Ch: g.BottomLeft, SGR: sgr})
	f.Set(x+w-1, y+h-1, Cell{Ch: g.BottomRight, SGR: sgr})
}

// Text writes s from x, y in one style and returns the column after it. Each
// character goes to one cell, or to two if it is wide, with all its runes (see
// text.Grapheme). Text past the right edge is cut off. A wide character that
// would not fit is dropped, and so are control characters. A wide character
// that the left edge cuts shows as a blank.
func (f *Frame) Text(x, y int, s, sgr string) int {
	s = string([]rune(s)) // invalid bytes become U+FFFD
	for s != "" {
		ch, w := text.Grapheme(s)
		s = s[len(ch):]
		if w == 0 {
			continue // control characters, and marks without a character
		}
		if x+w > f.Cols {
			break
		}
		f.Set(x, y, Cell{Ch: ch, SGR: sgr})
		if w == 2 {
			// Without its left half, the character is a blank.
			f.Set(x+1, y, Cell{SGR: sgr, Cont: x >= 0})
		}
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
// is nil or has another size, and leaves the style reset. It hides the
// cursor while it draws, then shows it as f.Cursor says. It expects automatic
// wrap (mode 7) to be on, the default, and can turn it off and on again. Wrap
// it in BeginSync and EndSync for a tear-free update.
//
// Flush writes all of it in one call of w.Write, and returns its error. It
// makes the bytes anew for each frame; AppendFlush writes the same bytes into
// a buffer that the caller keeps.
func (f *Frame) Flush(w io.Writer, prev *Frame) error {
	_, err := w.Write(f.AppendFlush(nil, prev))
	return err
}

// AppendFlush appends to dst what Flush writes for f and prev, and returns
// the extended slice, as the append functions of package strconv do. It grows
// dst only when it has no room, so a caller that keeps the result and passes
// it again, cut to its start or to what it wrote before the frame, makes no
// new memory once the buffer has the size of its frames:
//
//	buf = append(buf[:0], "\x1b[?2026h"...) // BeginSync
//	buf = f.AppendFlush(buf, prev)
//	buf = append(buf, "\x1b[?2026l"...) // EndSync
//	_, err = out.Write(buf)
//
// The caller owns dst and the result; AppendFlush keeps no reference to them,
// and f and prev only for the time of the call. A frame that changed a lot
// makes the buffer large: a caller that keeps it can drop it after such a
// frame, so that it does not keep that memory.
func (f *Frame) AppendFlush(dst []byte, prev *Frame) []byte {
	dst = append(dst, "\x1b[?25l"...)
	for y := 0; y < f.Rows; y++ {
		if f.rowEqual(prev, y) {
			continue
		}
		dst = appendMove(dst, 0, y)
		dst = append(dst, "\x1b[0m"...)
		cur, link := "", ""
		for x := 0; x < f.Cols; x++ {
			c := f.Cells[y*f.Cols+x]
			if c.Cont {
				continue
			}
			if c.SGR != cur {
				dst = append(dst, "\x1b[0m"...)
				dst = append(dst, c.SGR...)
				cur = c.SGR
			}
			if c.Link != link {
				dst = appendLink(dst, c.Link)
				link = c.Link
			}
			cells := 1
			if next := f.At(x+1, y); next != nil && next.Cont {
				cells = 2
			}
			if c.Ch == "" {
				dst = append(dst, "  "[:cells]...)
			} else if sum := runeWidths(c.Ch); sum != cells {
				dst = f.appendSequence(dst, x, y, cells, c.Ch, sum)
			} else {
				dst = append(dst, c.Ch...)
			}
		}
		if link != "" {
			dst = appendLink(dst, "")
		}
		dst = append(dst, "\x1b[0m"...)
	}
	if c := f.Cursor; c.Visible && f.At(c.X, c.Y) != nil {
		dst = appendMove(dst, c.X, c.Y)
		dst = append(dst, "\x1b["...)
		dst = strconv.AppendInt(dst, int64(c.Shape), 10)
		dst = append(dst, " q\x1b[?25h"...)
	}
	return dst
}

// appendMove appends the move of the cursor to column x of row y.
func appendMove(dst []byte, x, y int) []byte {
	dst = append(dst, "\x1b["...)
	dst = strconv.AppendInt(dst, int64(y+1), 10)
	dst = append(dst, ';')
	dst = strconv.AppendInt(dst, int64(x+1), 10)
	return append(dst, 'H')
}

func runeWidths(s string) int {
	w := 0
	for _, r := range s {
		w += text.RuneWidth(r)
	}
	return w
}

// appendSequence appends a character whose runes, one by one, do not take
// the cells that it has in the frame. Terminals do not agree on its width: some
// draw each rune on its own, in sum cells. So it first blanks the cells of the
// character, for a terminal that draws less. Then it moves the cursor to the
// cell after them, so the next cells replace what a terminal draws too much.
// Near the right edge it turns automatic wrap off; tmux then shows only the
// first emoji of a sequence in the last two columns.
func (f *Frame) appendSequence(dst []byte, x, y, cells int, ch string, sum int) []byte {
	dst = append(dst, "  "[:cells]...)
	dst = appendMove(dst, x, y)
	if x+sum >= f.Cols {
		// Do not let it wrap to the next row. tmux can wrap a skin tone that
		// ends in the last column, so this is also for an exact fit.
		dst = append(dst, "\x1b[?7l"...)
		dst = append(dst, ch...)
		dst = append(dst, "\x1b[?7h"...)
	} else {
		dst = append(dst, ch...)
	}
	if x+cells < f.Cols {
		dst = appendMove(dst, x+cells, y)
	}
	return dst
}

// appendLink starts the hyperlink uri, or ends the last one if uri is empty or
// not valid. Cells with the same URI get the same ID, so the terminal knows that
// they belong together, also over several rows. The ID is the FNV-1a hash of
// the URI, in base 36.
func appendLink(dst []byte, uri string) []byte {
	for i := range len(uri) {
		if uri[i] < 0x20 || uri[i] > 0x7e {
			uri = ""
			break
		}
	}
	if uri == "" {
		return append(dst, "\x1b]8;;\x1b\\"...)
	}
	const offset64, prime64 = 14695981039346656037, 1099511628211
	h := uint64(offset64)
	for i := range len(uri) {
		h ^= uint64(uri[i])
		h *= prime64
	}
	dst = append(dst, "\x1b]8;id="...)
	dst = strconv.AppendUint(dst, h, 36)
	dst = append(dst, ';')
	dst = append(dst, uri...)
	return append(dst, "\x1b\\"...)
}
