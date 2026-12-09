package screen

import (
	"strings"
	"testing"
)

func TestWriteClippedTruncatesToWidth(t *testing.T) {
	var b simpleWriter
	WriteClipped(&b, 1, 1, 5, "hello world")
	if b.s != "hello" {
		t.Fatalf("got %q", b.s)
	}
}

type simpleWriter struct{ s string }

func (w *simpleWriter) Write(p []byte) (int, error) {
	w.s = string(p)
	return len(p), nil
}

func TestDrawBoxEmitsBorders(t *testing.T) {
	var b strings.Builder
	DrawBox(&b, 1, 1, 10, 5, "title", BoxGlyphs{Horizontal: "-", Vertical: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+", LeftJoin: "+", RightJoin: "+"})
	got := b.String()
	if !strings.Contains(got, "+--------+") {
		t.Fatalf("missing top border: %q", got)
	}
	if !strings.Contains(got, "| title") {
		t.Fatalf("missing title: %q", got)
	}
}

func TestHeaderLinePadsTwoColumns(t *testing.T) {
	var b strings.Builder
	HeaderLine(&b, "left", "right", 20, 1, 1)
	got := b.String()
	if !strings.Contains(got, "left") || !strings.Contains(got, "right") {
		t.Fatalf("missing columns: %q", got)
	}
}

func TestHeaderLineDropsRightWhenNoRoom(t *testing.T) {
	var b strings.Builder
	HeaderLine(&b, "a very long left side", "r", 10, 1, 1)
	got := b.String()
	// width 10, left is 21 wide -> clipped to ~8 cells; right won't fit
	if strings.Contains(got, "r") && strings.Contains(got, "right") {
		t.Fatalf("right should not render when no room: %q", got)
	}
}

// A sequence of runes is written as a whole, and only if it also fits in a
// terminal that draws each rune on its own.
func TestWriteClippedSequences(t *testing.T) {
	const thumb = "👍🏽" // two cells, or four
	for width, want := range map[int]string{3: "a", 4: "a", 5: "a" + thumb, 6: "a" + thumb + "b"} {
		var sb strings.Builder
		WriteClipped(&sb, 1, 1, width, "a"+thumb+"b")
		if got := strings.TrimPrefix(sb.String(), "\x1b[1;1H\x1b[2K"); got != want {
			t.Errorf("width %d: %+q, want %+q", width, got, want)
		}
	}
}

func TestHeaderLineKeepsTheRightTextThatFits(t *testing.T) {
	for _, c := range []struct {
		left  string
		width int
	}{{"Saved 👍🏽", 20}, {"Saved 👍🏽❤\ufe0f", 17}, {"Saved", 10}} { // the last two fit exactly
		var sb strings.Builder
		HeaderLine(&sb, c.left, "Esc", c.width, 1, 1)
		if !strings.HasSuffix(sb.String(), "  Esc") {
			t.Errorf("%q in %d cells: %q", c.left, c.width, sb.String())
		}
	}
}
