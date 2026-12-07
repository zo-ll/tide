package screen_test

import (
	"strconv"
	"strings"
	"testing"
)

// charWidths has the width of each character that the tests draw, as a
// terminal shows it. It does not come from package text: if the frame and the
// emulator used the same function, no test could find a wrong width. All
// printable ASCII characters take one cell and are not in the map.
var charWidths = map[string]int{
	"─": 1, "│": 1, "┌": 1, "┐": 1, "└": 1, "┘": 1,
	"è": 1, "é": 1,
	"漢": 2, "字": 2, "界": 2, "한": 2, "Ａ": 2, "😀": 2,
	"✅": 2, "⚡": 2, "🌡": 1, "ש\u05b8": 1, "क\u0941": 1, "a\u200b": 1,
	family: 2, thumb: 2, heart: 2, flag: 2, keycap: 2,
}

// partWidths has the parts of the sequences, for a terminal that draws each
// one on its own.
var partWidths = map[string]int{
	"👨": 2, "👩": 2, "👧": 2, "👍": 2, "🏽": 2, "❤": 1, "\U0001f1ee": 1, "\U0001f1f9": 1,
	"\u200d": 0, "\ufe0f": 0, "\u20e3": 0,
}

// Characters that are sequences of runes.
const (
	family = "👨\u200d👩\u200d👧"
	thumb  = "👍🏽"
	heart  = "❤\ufe0f"
	flag   = "\U0001f1ee\U0001f1f9"
	keycap = "1\ufe0f\u20e3"
)

var sequences = []string{family, thumb, heart, flag, keycap}

// emuCell is one cell of the emulator. The right half of a wide character has
// cont set.
type emuCell struct {
	ch    string
	style string // the SGR parameters since the last reset
	link  string
	cont  bool
}

// emulator is the part of a terminal that Frame.Flush needs. It fails the test
// for a sequence or a character that it does not know.
type emulator struct {
	t          *testing.T
	cols, rows int
	cells      []emuCell
	x, y       int
	wrap       bool // the last column is written: the next character wraps
	style      string
	link       string
	visible    bool
	shape      int
	noWrap     bool
	// runes makes a terminal that does not know the sequences, and draws each
	// of their runes on its own.
	runes bool
}

// newEmulator returns a terminal that shows old text in all cells, so a cell
// that Flush does not write is not blank.
func newEmulator(t *testing.T, cols, rows int) *emulator {
	e := &emulator{t: t, cols: cols, rows: rows, cells: make([]emuCell, cols*rows), visible: true}
	for i := range e.cells {
		e.cells[i].ch = "#"
	}
	return e
}

func (e *emulator) Write(p []byte) (int, error) {
	e.t.Helper()
	for s := string(p); s != ""; {
		switch {
		case strings.HasPrefix(s, "\x1b["):
			end := 2
			for end < len(s) && (s[end] < 0x40 || s[end] > 0x7e) {
				end++
			}
			if end == len(s) {
				e.t.Fatalf("sequence without an end: %q", s)
			}
			e.csi(s[2:end], s[end])
			s = s[end+1:]
		case strings.HasPrefix(s, "\x1b]8;"):
			body, rest, ok := strings.Cut(s[4:], "\x1b\\")
			if !ok {
				e.t.Fatalf("hyperlink without an end: %q", s)
			}
			_, e.link, _ = strings.Cut(body, ";")
			s = rest
		default:
			ch, w := e.next(s)
			e.put(ch, w)
			s = s[len(ch):]
		}
	}
	return len(p), nil
}

// next returns the character at the start of s and its width.
func (e *emulator) next(s string) (string, int) {
	e.t.Helper()
	best, width := "", 0
	if s[0] >= 0x20 && s[0] < 0x7f {
		best, width = s[:1], 1
	}
	widths := charWidths
	if e.runes {
		widths = partWidths
	}
	for ch, w := range widths {
		if len(ch) > len(best) && strings.HasPrefix(s, ch) {
			best, width = ch, w
		}
	}
	if best == "" {
		e.t.Fatalf("no width in charWidths for the start of %+q", s)
	}
	return best, width
}

func (e *emulator) csi(params string, final byte) {
	e.t.Helper()
	switch {
	case final == 'H':
		row, col, _ := strings.Cut(params, ";")
		e.y, e.x, e.wrap = e.num(row)-1, e.num(col)-1, false
		if e.x < 0 || e.x >= e.cols || e.y < 0 || e.y >= e.rows {
			e.t.Fatalf("cursor outside the screen: %q", params)
		}
	case final == 'm':
		e.sgr(params)
	case final == 'q' && strings.HasSuffix(params, " "):
		e.shape = e.num(strings.TrimSuffix(params, " "))
	case params == "?25" && (final == 'h' || final == 'l'):
		e.visible = final == 'h'
	case params == "?7" && (final == 'h' || final == 'l'):
		e.noWrap = final == 'l'
	default:
		e.t.Fatalf("unknown sequence: CSI %q %q", params, final)
	}
}

func (e *emulator) num(s string) int {
	e.t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		e.t.Fatalf("not a number: %q", s)
	}
	return n
}

// sgr adds the parameters to the style. 0 resets it, but not as a part of a
// color, such as 48;2;255;0;0.
func (e *emulator) sgr(params string) {
	ps := strings.Split(params, ";")
	for len(ps) > 0 {
		n := 1
		if (ps[0] == "38" || ps[0] == "48" || ps[0] == "58") && len(ps) > 1 {
			n = min(map[string]int{"5": 3, "2": 5}[ps[1]], len(ps))
			if n == 0 {
				e.t.Fatalf("unknown color: %q", params)
			}
		}
		p := strings.Join(ps[:n], ";")
		ps = ps[n:]
		switch {
		case p == "" || p == "0":
			e.style = ""
		case e.style == "":
			e.style = p
		default:
			e.style += ";" + p
		}
	}
}

// put writes a character at the cursor.
func (e *emulator) put(ch string, w int) {
	if w == 0 { // joins the character before it
		x := e.x - 1
		if e.wrap {
			x = e.x
		}
		if x > 0 && e.cells[e.y*e.cols+x].cont {
			x--
		}
		e.cells[e.y*e.cols+x].ch += ch
		return
	}
	if e.noWrap {
		e.x, e.wrap = min(e.x, e.cols-w), false
	}
	if e.wrap || e.x+w > e.cols {
		e.x, e.wrap = 0, false
		if e.y++; e.y == e.rows { // scroll
			e.y--
			e.cells = append(e.cells[e.cols:], make([]emuCell, e.cols)...)
		}
	}
	for i := range w {
		e.clearHalf(e.x + i)
		e.cells[e.y*e.cols+e.x+i] = emuCell{style: e.style, link: e.link, cont: i > 0}
	}
	e.cells[e.y*e.cols+e.x].ch = ch
	e.x += w
	if e.x == e.cols {
		e.x, e.wrap = e.cols-1, true
	}
}

// clearHalf clears the other half of a wide character at column x.
func (e *emulator) clearHalf(x int) {
	row := e.cells[e.y*e.cols : (e.y+1)*e.cols]
	if row[x].cont {
		row[x-1].ch = " "
	}
	if x+1 < e.cols && row[x+1].cont {
		row[x+1] = emuCell{ch: " ", style: row[x+1].style, link: row[x+1].link}
	}
}

// text returns the rows that the terminal shows, without spaces at their end.
func (e *emulator) text() string {
	var rows []string
	for y := range e.rows {
		row := ""
		for _, c := range e.cells[y*e.cols : (y+1)*e.cols] {
			row += c.ch
		}
		rows = append(rows, strings.TrimRight(row, " "))
	}
	return strings.Join(rows, "\n")
}
