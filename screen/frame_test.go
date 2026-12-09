package screen

import (
	"regexp"
	"strings"
	"testing"
)

func TestFrameTextWideAndCombining(t *testing.T) {
	f := NewFrame(6, 1)
	end := f.Text(0, 0, "a漢é\n", "")
	if end != 4 {
		t.Fatalf("end column %d, want 4", end)
	}
	if c := f.At(1, 0); c.Ch != "漢" || c.Cont {
		t.Fatalf("wide cell: %+v", *c)
	}
	if c := f.At(2, 0); !c.Cont {
		t.Fatalf("continuation cell: %+v", *c)
	}
	if c := f.At(3, 0); c.Ch != "é" {
		t.Fatalf("combining mark not joined: %q", c.Ch)
	}
	// A wide rune that does not fit at the edge is dropped.
	g := NewFrame(2, 1)
	if end := g.Text(1, 0, "漢", ""); end != 1 {
		t.Fatalf("wide rune at edge: end %d", end)
	}
}

func TestFrameFlushOnlyChangedRows(t *testing.T) {
	a := NewFrame(3, 3)
	a.Text(0, 0, "abc", "")
	a.Text(0, 1, "def", "\x1b[1m")
	var full strings.Builder
	a.Flush(&full, nil)
	for _, want := range []string{"\x1b[1;1H", "\x1b[2;1H", "\x1b[3;1H", "\x1b[1mdef"} {
		if !strings.Contains(full.String(), want) {
			t.Fatalf("full flush %q is missing %q", full.String(), want)
		}
	}

	b := NewFrame(3, 3)
	copy(b.Cells, a.Cells)
	b.Set(1, 2, Cell{Ch: "x"})
	var diff strings.Builder
	b.Flush(&diff, a)
	got := diff.String()
	if strings.Contains(got, "\x1b[1;1H") || strings.Contains(got, "\x1b[2;1H") {
		t.Fatalf("unchanged rows were redrawn: %q", got)
	}
	if !strings.Contains(got, "\x1b[3;1H") || !strings.Contains(got, " x ") {
		t.Fatalf("changed row not drawn: %q", got)
	}
}

func TestFrameFlushSkipsContinuation(t *testing.T) {
	f := NewFrame(3, 1)
	f.Text(0, 0, "漢x", "")
	var sb strings.Builder
	f.Flush(&sb, nil)
	if !strings.Contains(sb.String(), "漢x") {
		t.Fatalf("got %q", sb.String())
	}
}

func TestFrameFlushPlacesCursor(t *testing.T) {
	f := NewFrame(4, 2)
	var hidden strings.Builder
	f.Flush(&hidden, nil)
	if !strings.HasPrefix(hidden.String(), "\x1b[?25l") || strings.Contains(hidden.String(), "\x1b[?25h") {
		t.Fatalf("cursor not hidden: %q", hidden.String())
	}
	f.Cursor = Cursor{Visible: true, X: 3, Y: 1, Shape: CursorBar}
	var shown strings.Builder
	f.Flush(&shown, f) // no row changed: only the cursor is written
	if got, want := shown.String(), "\x1b[?25l\x1b[2;4H\x1b[6 q\x1b[?25h"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	f.Cursor.X = 4 // outside the frame
	var outside strings.Builder
	f.Flush(&outside, f)
	if strings.Contains(outside.String(), "\x1b[?25h") {
		t.Fatalf("cursor outside the frame was shown: %q", outside.String())
	}
}

func TestFrameBox(t *testing.T) {
	f := NewFrame(5, 4)
	f.Set(2, 1, Cell{Ch: "x"})
	f.Box(0, 0, 4, 3, BoxGlyphs{Horizontal: "─", Vertical: "│", TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘"}, "")
	var rows []string
	for y := 0; y < f.Rows; y++ {
		row := ""
		for x := 0; x < f.Cols; x++ {
			if c := f.At(x, y).Ch; c != "" {
				row += c
			} else {
				row += "."
			}
		}
		rows = append(rows, row)
	}
	want := []string{"┌──┐.", "│.x│.", "└──┘.", "....."}
	if strings.Join(rows, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(rows, "\n"))
	}
	NewFrame(2, 2).Box(1, 1, 1, 5, BoxGlyphs{}, "") // too small, partly outside: no panic
}

// Writing over either half of a wide character blanks the other half, so
// Flush writes rows of the right width.
func TestFrameSetSplitsNoWideCharacter(t *testing.T) {
	f := NewFrame(6, 1)
	f.Text(0, 0, "界ab界", "")
	f.Set(1, 0, Cell{Ch: "|"}) // the right half of the first 界
	f.Set(4, 0, Cell{Ch: "|"}) // the left half of the second 界
	var sb strings.Builder
	f.Flush(&sb, nil)
	if !strings.Contains(sb.String(), " |ab| ") {
		t.Fatalf("got %q", sb.String())
	}
}

func TestFrameFlushLinks(t *testing.T) {
	f := NewFrame(5, 2)
	link := func(x, y int, ch, uri string) { f.Set(x, y, Cell{Ch: ch, Link: uri}) }
	link(1, 0, "a", "https://x.org/1")
	link(2, 0, "b", "https://x.org/1")
	link(3, 0, "c", "https://x.org/2")
	link(4, 1, "d", "https://x.org/1") // to the end of the row
	link(0, 1, "e", "https://x.org/\x1b]52;c;aGk=\a")
	var sb strings.Builder
	if err := f.Flush(&sb, nil); err != nil {
		t.Fatal(err)
	}
	got := regexp.MustCompile(`id=\w+`).ReplaceAllString(sb.String(), "id=N")
	const one, two, end = "\x1b]8;id=N;https://x.org/1\x1b\\", "\x1b]8;id=N;https://x.org/2\x1b\\", "\x1b]8;;\x1b\\"
	for _, want := range []string{" " + one + "ab" + two + "c" + end + " ", end + "e", one + "d" + end} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
	if strings.Contains(got, "]52") {
		t.Error("a link wrote another sequence")
	}
	if ids := regexp.MustCompile(`id=\w+;https://x.org/1`).FindAllString(sb.String(), -1); len(ids) != 2 || ids[0] != ids[1] {
		t.Errorf("the parts of one link have the IDs %v", ids)
	}
}

// tmux wraps a skin tone that ends in the last column, so Flush turns wrap off
// for a sequence that fits exactly.
func TestFrameFlushDoesNotWrapASequence(t *testing.T) {
	f := NewFrame(10, 1)
	f.Text(7, 0, "☝🏽b", "")
	var sb strings.Builder
	f.Flush(&sb, nil)
	if want := "\x1b[?7l☝🏽\x1b[?7h\x1b[1;10Hb"; !strings.Contains(sb.String(), want) {
		t.Errorf("%q is not in %q", want, sb.String())
	}
}
