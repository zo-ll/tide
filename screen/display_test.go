// Tests of what the user sees after a terminal read the output of Flush. The
// tests of the widgets are here too, because they use the same emulator.

package screen_test

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/widget"
)

// show flushes f to a new terminal.
func show(t *testing.T, f *screen.Frame) *emulator {
	t.Helper()
	e := newEmulator(t, f.Cols, f.Rows)
	if err := f.Flush(e, nil); err != nil {
		t.Fatal(err)
	}
	return e
}

func wantScreen(t *testing.T, e *emulator, want ...string) {
	t.Helper()
	if got := e.text(); got != strings.Join(want, "\n") {
		t.Errorf("screen:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func wantCursor(t *testing.T, e *emulator, x, y int, shape screen.CursorShape) {
	t.Helper()
	if !e.visible || e.x != x || e.y != y || e.shape != int(shape) {
		t.Errorf("cursor visible=%v at %d,%d shape %d, want %d,%d shape %d", e.visible, e.x, e.y, e.shape, x, y, shape)
	}
}

func TestDisplayFrame(t *testing.T) {
	f := screen.NewFrame(8, 4)
	f.Text(0, 0, "a漢éb", "\x1b[1;31m")
	f.Text(6, 0, "界", "") // ends in the last column
	f.Text(0, 1, "漢字漢字", "")
	f.Set(1, 1, screen.Cell{Ch: "|"})
	f.Set(6, 1, screen.Cell{Ch: "|"})
	f.Text(5, 2, "ab漢", "") // the wide character does not fit
	f.Set(0, 3, screen.Cell{Ch: "x", Link: "https://x.org"})
	f.Cursor = screen.Cursor{Visible: true, X: 5, Y: 2, Shape: screen.CursorBlock}
	e := show(t, f)
	wantScreen(t, e, "a漢éb 界", " |字漢|", "     ab", "x")
	wantCursor(t, e, 5, 2, screen.CursorBlock)
	if c := e.cells[1]; c.style != "1;31" {
		t.Errorf("style of 漢: %q", c.style)
	}
	if c := e.cells[6]; c.style != "" {
		t.Errorf("style of 界: %q", c.style)
	}
	if a, b := e.cells[24], e.cells[25]; a.link != "https://x.org" || b.link != "" {
		t.Errorf("links %q and %q", a.link, b.link)
	}
}

// A style that changes under the same text is a change of the screen.
func TestDisplayStyleChange(t *testing.T) {
	red, plain := screen.NewFrame(7, 1), screen.NewFrame(7, 1)
	red.Text(0, 0, "Delete?", "\x1b[48;2;255;0;0m")
	plain.Text(0, 0, "Delete?", "")
	e := show(t, red)
	if got := e.cells[0].style; got != "48;2;255;0;0" {
		t.Errorf("style %q, want red", got)
	}
	if err := plain.Flush(e, red); err != nil {
		t.Fatal(err)
	}
	if got := e.cells[0].style; got != "" {
		t.Errorf("style %q, want the default", got)
	}
}

func TestDisplayEmojiAndMarks(t *testing.T) {
	f := screen.NewFrame(8, 3)
	f.Text(0, 0, "✅ab⚡c", "")
	f.Text(0, 1, "🌡ab", "")
	f.Text(0, 2, "ש\u05b8क\u0941a\u200bb", "")
	wantScreen(t, show(t, f), "✅ab⚡c", "🌡ab", "ש\u05b8क\u0941a\u200bb")
	if got := f.At(1, 2).Ch; got != "क\u0941" {
		t.Errorf("cell 1,2 has %+q", got)
	}
}

func TestDisplaySequences(t *testing.T) {
	f := screen.NewFrame(14, 1)
	f.Text(0, 0, family+"a"+thumb+"b"+heart+flag+keycap+"c", "")
	wantScreen(t, show(t, f), family+"a"+thumb+"b"+heart+flag+keycap+"c")
	for i, ch := range []string{family, "", "a", thumb, "", "b", heart, "", flag, "", keycap, "", "c", ""} {
		if got := f.At(i, 0).Ch; got != ch {
			t.Errorf("cell %d has %+q, want %+q", i, got, ch)
		}
	}
	// A sequence that does not fit is dropped as a whole.
	g := screen.NewFrame(3, 1)
	if end := g.Text(0, 0, "ab"+family, ""); end != 2 || g.At(2, 0).Ch != "" {
		t.Errorf("end %d, last cell %+q", end, g.At(2, 0).Ch)
	}
}

// In a terminal that draws each rune of a sequence on its own, the text after
// the sequence and the other rows stay in their place.
func TestDisplaySequencesInATerminalWithoutThem(t *testing.T) {
	for _, ch := range sequences {
		f := screen.NewFrame(10, 2)
		f.Text(0, 0, ch+"abcdef", "")
		f.Text(8, 0, ch, "") // at the end of the row
		f.Text(0, 1, "next row", "")
		e := newEmulator(t, 10, 2)
		e.runes = true
		for _, prev := range []*screen.Frame{nil, screen.NewFrame(10, 2)} {
			if prev != nil {
				copy(prev.Cells[10:], f.Cells[10:]) // only the first row changed
			}
			if err := f.Flush(e, prev); err != nil {
				t.Fatal(err)
			}
			rows := strings.Split(e.text(), "\n")
			if !strings.Contains(rows[0], "abcdef") || e.cells[2].ch != "a" || e.cells[7].ch != "f" || rows[1] != "next row" {
				t.Errorf("%+q: the screen is\n%s", ch, e.text())
			}
			if strings.Contains(rows[0], "#") {
				t.Errorf("%+q: old text stayed on the screen:\n%s", ch, e.text())
			}
		}
	}
}

// randomDraw changes f with the calls that an app uses.
func randomDraw(r *rand.Rand, f *screen.Frame) {
	chars := []string{"a", "b", " ", "~"}
	for ch := range charWidths {
		chars = append(chars, ch)
	}
	slices.Sort(chars) // the order of a map is not the same in each run
	styles := []string{"", "\x1b[1m", "\x1b[7m", "\x1b[38;5;0m", "\x1b[1;48;2;255;0;0m"}
	links := []string{"", "https://x.org/1", "https://x.org/2"}
	sgr := styles[r.Intn(len(styles))]
	x, y := r.Intn(f.Cols+2)-2, r.Intn(f.Rows)
	switch r.Intn(5) {
	case 0, 1:
		s := ""
		for range r.Intn(f.Cols) {
			s += chars[r.Intn(len(chars))]
		}
		f.Text(x, y, s, sgr)
	case 2:
		f.Set(x, y, screen.Cell{Ch: "x", SGR: sgr, Link: links[r.Intn(len(links))]})
	case 3:
		f.Fill(x, y, r.Intn(5), r.Intn(3), screen.Cell{SGR: sgr})
	case 4:
		f.Box(x, y, r.Intn(8), r.Intn(5), screen.BoxGlyphs{Horizontal: "─", Vertical: "│", TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘"}, sgr)
	}
	f.Cursor = screen.Cursor{Visible: r.Intn(3) > 0, X: r.Intn(f.Cols), Y: r.Intn(f.Rows), Shape: screen.CursorShape(r.Intn(7))}
}

// A terminal that got only the changed rows of each frame shows the same as a
// terminal that got the last frame completely, and both show the cells of the
// frame.
func TestDisplayUpdatesMatchFullRedraw(t *testing.T) {
	for seed := range int64(50) {
		r := rand.New(rand.NewSource(seed))
		cols, rows := 4+r.Intn(12), 2+r.Intn(5)
		updated := newEmulator(t, cols, rows)
		var prev *screen.Frame
		for step := range 40 {
			f := screen.NewFrame(cols, rows)
			if prev != nil && r.Intn(5) > 0 {
				copy(f.Cells, prev.Cells)
			}
			for range 1 + r.Intn(3) {
				randomDraw(r, f)
			}
			if err := f.Flush(updated, prev); err != nil {
				t.Fatal(err)
			}
			prev = f
			full := show(t, f)
			if !slices.Equal(updated.cells, full.cells) {
				t.Fatalf("seed %d, step %d: after updates:\n%s\nafter a full redraw:\n%s", seed, step, updated.text(), full.text())
			}
			for i, c := range f.Cells {
				want := c.Ch
				if want == "" && !c.Cont {
					want = " "
				}
				if got := full.cells[i]; got.ch != want || got.cont != c.Cont || !c.Cont && got.style != strings.TrimSuffix(strings.TrimPrefix(c.SGR, "\x1b["), "m") {
					t.Fatalf("seed %d, step %d: cell %d,%d shows %+v, want %+v, on the screen:\n%s", seed, step, i%cols, i/cols, got, c, full.text())
				}
			}
			if updated.visible != f.Cursor.Visible {
				t.Fatalf("seed %d, step %d: cursor visible=%v", seed, step, updated.visible)
			}
			if f.Cursor.Visible {
				wantCursor(t, updated, f.Cursor.X, f.Cursor.Y, f.Cursor.Shape)
			}
		}
	}
}

func TestDisplayPicker(t *testing.T) {
	p := &widget.Picker{Title: "Open", Items: []string{"alpha", "漢字", "gamma"}, Style: look}
	p.Key(input.Key{Name: input.KeyDown})
	f := screen.NewFrame(24, 9)
	f.Fill(0, 0, 24, 9, screen.Cell{Ch: "."})
	p.Draw(f)
	e := show(t, f)
	wantScreen(t, e,
		"........................",
		"┌─ Open ───────────────┐",
		"│ search:              │",
		"│                      │",
		"│   alpha              │",
		"│ > 漢字               │",
		"│   gamma              │",
		"└──────────────────────┘",
		"........................",
	)
	if e.visible {
		t.Error("the cursor is visible")
	}
	for x := range 24 {
		want := ""
		if x >= 2 && x < 22 {
			want = "7"
		}
		if got := e.cells[5*24+x].style; got != want {
			t.Errorf("column %d of the selected row has the style %q, want %q", x, got, want)
		}
	}
}

// look is a style for the tests: tide has none of its own.
var look = widget.Style{
	Border: screen.BoxGlyphs{Horizontal: "─", Vertical: "│", TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘"},
	Marker: "  ", SelectedMarker: "> ", SelectedSGR: "\x1b[7m",
}

func TestDisplayPrompt(t *testing.T) {
	p := widget.NewPrompt("Rename", "name: ", "漢字b")
	p.Style = look
	p.Key(input.Key{Name: input.KeyLeft})
	f := screen.NewFrame(32, 7)
	p.Draw(f)
	e := show(t, f)
	wantScreen(t, e,
		"",
		"┌─ Rename ─────────────────────┐",
		"│ name: 漢字b                  │",
		"│                              │",
		"│ Enter confirms, Esc cancels  │",
		"└──────────────────────────────┘",
		"",
	)
	wantCursor(t, e, 12, 2, screen.CursorBar)
}

func TestDisplayConfirm(t *testing.T) {
	c := &widget.Confirm{Question: "Delete 漢字?", Style: look}
	f := screen.NewFrame(24, 7)
	c.Draw(f)
	e := show(t, f)
	wantScreen(t, e,
		"",
		"┌─ Confirm ────────────┐",
		"│ Delete 漢字?         │",
		"│                      │",
		"│  Yes    No           │",
		"└──────────────────────┘",
		"",
	)
	if e.visible {
		t.Error("the cursor is visible")
	}
	if yes, no := e.cells[4*24+3].style, e.cells[4*24+10].style; yes != "" || no != "7" {
		t.Errorf("styles of Yes %q and No %q, want the selection on No", yes, no)
	}
}
