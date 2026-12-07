package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/zo-ll/tide/screen"
)

func TestSplitAndDescribe(t *testing.T) {
	want := []line{
		{"a", "key a (U+0061)"},
		{"è", "key è (U+00E8)"},
		{"\x03", "key ctrl+c (U+0063)"},
		{"\x1b[A", "key up"},
		{"\x1bOP", "key f1"},
		{"\x1b[99;5u", "key ctrl+c (U+0063)"},
		{"\x1bx", "key alt+x (U+0078)"},
		{"\x1b]", "key alt+] (U+005D)"},
		{"2", "key 2 (U+0032)"},
		{"\x1b[25~", "no event"},
		{"\x1b[200~a\nb\x1b[A\x1b[201~", `paste "a\nb\x1b[A"`},
		{"\x1b[<0;3;4M", "mouse button 0 pressed at 2,3"},
		{"\x1b[<32;3;4M", "mouse button 0 moved at 2,3"},
		{"\x1b[<0;3;4m", "mouse button 0 released at 2,3"},
		{"\x1b[<81;3;4M", "mouse ctrl+wheel 0,1 at 2,3"},
		{"\x1b[I", "focus gained"},
		{"\x1b[O", "focus lost"},
		{"\x1b", "key escape"},
	}
	all := ""
	for _, l := range want {
		all += l.raw
	}
	src, units := make(chan byte, len(all)), make(chan string)
	for i := range len(all) {
		src <- all[i]
	}
	close(src)
	go split(src, units)
	var got []line
	for raw := range units {
		var a app
		a.input(raw)
		got = append(got, a.lines...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestApp(t *testing.T) {
	a := app{kitty: true}
	for _, raw := range []string{"\x1bOQ", "\x03", "n", "x", "\x1b[99;5u"} {
		if a.input(raw) {
			t.Fatalf("%q stopped the program", raw)
		}
	}
	if a.kitty {
		t.Error("F2 did not switch the kitty protocol off")
	}
	if len(a.lines) != 5 {
		t.Errorf("%d lines, want all 5 inputs", len(a.lines))
	}
	f := screen.NewFrame(60, 12)
	a.draw(f)
	a.draw(screen.NewFrame(1, 1)) // must not panic
	text := ""
	for _, c := range f.Cells {
		text += c.Ch
	}
	if !strings.Contains(text, "Stop tidekeys?") {
		t.Errorf("no question on the screen: %q", text)
	}
	if !a.input("y") {
		t.Error("y did not stop the program")
	}
}

func TestLongInputTakesSeveralRows(t *testing.T) {
	const paste = "The quick brown fox jumps over the lazy dog."
	var a app
	a.input("a")
	a.input(pasteStart + paste + pasteEnd)
	f := screen.NewFrame(60, 8)
	a.draw(f)
	var left, right string
	for y := 3; y < f.Rows; y++ {
		for x := range f.Cols {
			if ch := f.At(x, y).Ch; x < 30 {
				left += ch
			} else {
				right += ch
			}
		}
	}
	if want := `"\x1b[200~` + paste + `\x1b[201~"`; left != want {
		t.Errorf("bytes %s, want %s", left, want)
	}
	if want := `paste "` + paste + `"`; right != want {
		t.Errorf("event %s, want %s", right, want)
	}
}
