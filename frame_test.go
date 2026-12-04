package tide

import (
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
