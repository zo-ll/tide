package widget

import (
	"strings"
	"testing"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
)

func TestFieldKeys(t *testing.T) {
	for _, c := range []struct{ initial, script, want string }{ // | is the cursor
		{"", "hi", "hi|"},
		{"abc", "{left}{left}", "a|bc"},
		{"abc", "{home}{right}{backspace}", "|bc"},
		{"abc", "{home}{delete}", "|bc"},
		{"abc", "{delete}", "abc|"},
		{"abc", "{home}{backspace}", "|abc"},
		{"a👍🏽b", "{home}{right}{delete}", "a|b"},
		{"a👍🏽b", "{left}{backspace}", "a|b"},
		{"abc", "{^a}x{^e}y", "xabcy|"},
		{"one two", "{left}{^w}", "one |o"},
		{"one two", "{left}{^u}", "|o"},
	} {
		f := NewField(c.initial)
		for _, k := range keys(c.script) {
			if !f.Key(k) {
				t.Errorf("%q: %v not handled", c.script, k)
			}
		}
		if got := f.before + "|" + f.after; got != c.want || f.Text() != strings.Replace(c.want, "|", "", 1) {
			t.Errorf("%q + %s: %q, want %q", c.initial, c.script, got, c.want)
		}
	}
	f := NewField("ab")
	for _, k := range keys("{enter}{tab}{escape}{up}{^c}") {
		if f.Key(k) {
			t.Errorf("%v handled", k)
		}
	}
	if f.Key(input.Key{Rune: 'u', Mods: input.ModCtrl | input.ModAlt}) || f.Text() != "ab" {
		t.Error("Ctrl+Alt+U changed the text")
	}
}

func TestPaste(t *testing.T) {
	f := NewField("ad")
	f.Key(input.Key{Name: input.KeyLeft})
	f.Paste("b\r\nc\rd\u2028e\x1b[31m\x07\u009b漢")
	if got, want := f.before+"|"+f.after, "ab c d e[31m漢|d"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	p := NewPrompt("t", "", "x")
	p.Paste("y\nz")
	if p.Text() != "xy z" {
		t.Errorf("prompt text %q", p.Text())
	}
}

func TestFieldDraw(t *testing.T) {
	for _, c := range []struct {
		text, script string
		w            int
		want         string // the cells of the field
		cursor       int
	}{
		{"ab", "", 5, "ab...", 2},
		{"abcd", "", 5, "abcd.", 4},
		{"abcdefg", "", 5, "defg.", 4},
		{"abcdefg", "{left}{left}", 5, "bcdef", 4},
		{"abcdefg", "{home}", 5, "abcde", 0},
		{"漢字漢字", "", 6, "漢字..", 4},
		{"漢字漢界", "{left}", 5, "漢界.", 2},
		{"a漢字", "{home}", 4, "a漢.", 0},
		{"ab", "", 1, ".", 0},
	} {
		f := screen.NewFrame(12, 3)
		f.Fill(0, 0, 12, 3, screen.Cell{Ch: "#"})
		fd := NewField(c.text)
		for _, k := range keys(c.script) {
			fd.Key(k)
		}
		cur := fd.Draw(f, 3, 1, c.w, "\x1b[7m")
		if want := (screen.Cursor{Visible: true, X: 3 + c.cursor, Y: 1, Shape: screen.CursorBar}); cur != want {
			t.Errorf("%q%s: cursor %+v, want %+v", c.text, c.script, cur, want)
		}
		row := ""
		for x := range f.Cols {
			cell := f.At(x, 1)
			if inside := x >= 3 && x < 3+c.w; inside != (cell.SGR == "\x1b[7m") {
				t.Errorf("%q%s: style %q in column %d", c.text, c.script, cell.SGR, x)
			}
			if cell.Ch == "" && !cell.Cont {
				row += "."
			}
			row += cell.Ch
		}
		if want := "###" + c.want + strings.Repeat("#", 9-c.w); row != want {
			t.Errorf("%q%s: %q, want %q", c.text, c.script, row, want)
		}
		if f.Cursor.Visible {
			t.Error("Draw changed the cursor of the frame")
		}
	}
	// The field is wider than the frame, for example after a resize.
	f := screen.NewFrame(6, 1)
	if c := NewField("abcdefg").Draw(f, 2, 0, 10, ""); c.X != 5 || f.At(4, 0).Ch != "g" {
		t.Errorf("cursor %+v, %q before it", c, f.At(4, 0).Ch)
	}
	if c := NewField("a").Draw(screen.NewFrame(3, 1), 0, 0, 0, ""); c.Visible {
		t.Error("a field without cells has a cursor")
	}
}
