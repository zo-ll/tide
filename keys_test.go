package tide

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// decodeAll feeds b to Decode, closes the source and collects every event.
func decodeAll(t *testing.T, b string) []Event {
	t.Helper()
	src := make(chan byte, len(b))
	for i := 0; i < len(b); i++ {
		src <- b[i]
	}
	close(src)
	var evs []Event
	for ev := range Decode(src) {
		evs = append(evs, ev)
	}
	return evs
}

func keyStrings(evs []Event) string {
	var p []string
	for _, ev := range evs {
		switch ev.Kind {
		case EventKey:
			p = append(p, ev.Key.String())
		case EventPaste:
			p = append(p, "paste:"+ev.Paste)
		case EventMouse:
			p = append(p, "mouse")
		}
	}
	return strings.Join(p, " ")
}

func TestDecodeKeys(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"text", "aZ1", "a Z 1"},
		{"utf8", "é漢", "é 漢"},
		{"enter tab backspace", "\r\t\x7f", "enter tab backspace"},
		{"space", " ", "space"},
		{"ctrl letters", "\x03\x01", "ctrl+c ctrl+a"},
		{"ctrl space", "\x00", "ctrl+space"},
		{"alt legacy", "\x1bx\x1bH", "alt+x alt+H"},
		{"arrows", "\x1b[A\x1bOB\x1b[1;3C\x1b[1;5D", "up down alt+right ctrl+left"},
		{"tilde keys", "\x1b[3~\x1b[5;2~\x1b[15~", "delete shift+page-up f5"},
		{"shift tab", "\x1b[Z", "shift+tab"},
		{"kitty escape", "\x1b[27u", "escape"},
		{"kitty alt and ctrl", "\x1b[113;3u\x1b[99;5u\x1b[104;4u", "alt+q ctrl+c shift+alt+h"},
		{"kitty enter", "\x1b[13;2u", "shift+enter"},
		{"paste", "\x1b[200~hi\x1b[A\n\x1b[201~", "paste:hi\x1b[A\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := keyStrings(decodeAll(t, c.in)); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestDecodeLoneEscapeTimesOut(t *testing.T) {
	src := make(chan byte, 4)
	evs := Decode(src)
	src <- 0x1b
	select {
	case ev := <-evs:
		if ev.Key.Name != KeyEscape || ev.Key.Mods != 0 {
			t.Fatalf("got %v, want escape", ev.Key)
		}
	case <-time.After(time.Second):
		t.Fatal("lone ESC was not reported")
	}
	src <- 'x'
	if ev := <-evs; ev.Key.Rune != 'x' || ev.Key.Mods != 0 {
		t.Fatalf("got %v, want plain x after the timeout", ev.Key)
	}
	close(src)
}

func TestDecodeMouse(t *testing.T) {
	evs := decodeAll(t, "\x1b[<0;10;5M\x1b[<0;10;5m\x1b[<65;3;4M\x1b[<36;1;1M")
	if len(evs) != 4 {
		t.Fatalf("got %d events", len(evs))
	}
	if m := evs[0].Mouse; !m.Press || m.X != 9 || m.Y != 4 || m.Button != 0 {
		t.Fatalf("press: %+v", m)
	}
	if m := evs[1].Mouse; m.Press {
		t.Fatalf("release: %+v", m)
	}
	if m := evs[2].Mouse; m.Wheel != 1 || m.X != 2 || m.Y != 3 {
		t.Fatalf("wheel: %+v", m)
	}
	if m := evs[3].Mouse; !m.Motion || m.Mods != ModShift {
		t.Fatalf("shift drag: %+v", m)
	}
}

func TestDecodeMouseExtraButtonsAndHorizontalWheel(t *testing.T) {
	evs := decodeAll(t, "\x1b[<128;4;2M\x1b[<129;4;2m\x1b[<160;5;2M\x1b[<66;1;1M\x1b[<67;1;1M\x1b[<35;2;2M")
	if len(evs) != 6 {
		t.Fatalf("got %d events", len(evs))
	}
	if m := evs[0].Mouse; m.Button != 8 || !m.Press || m.Wheel != 0 {
		t.Errorf("button 8 press: %+v", m)
	}
	if m := evs[1].Mouse; m.Button != 9 || m.Press {
		t.Errorf("button 9 release: %+v", m)
	}
	if m := evs[2].Mouse; m.Button != 8 || !m.Motion {
		t.Errorf("button 8 drag: %+v", m)
	}
	if m := evs[3].Mouse; m.WheelX != -1 || m.Wheel != 0 {
		t.Errorf("wheel left: %+v", m)
	}
	if m := evs[4].Mouse; m.WheelX != 1 || m.Wheel != 0 {
		t.Errorf("wheel right: %+v", m)
	}
	if m := evs[5].Mouse; m.Button != 3 || !m.Motion {
		t.Errorf("motion with no button: %+v", m)
	}
}

func TestKeyText(t *testing.T) {
	cases := []struct {
		k    Key
		want string
	}{
		{Key{Rune: 'a'}, "a"},
		{Key{Rune: 'a', Mods: ModCtrl}, ""},
		{Key{Name: KeySpace}, " "},
		{Key{Name: KeyEnter}, ""},
	}
	for _, c := range cases {
		if got := c.k.Text(); got != c.want {
			t.Errorf("%v.Text() = %q, want %q", c.k, got, c.want)
		}
	}
}

func TestKittyKeysRestoredOnClose(t *testing.T) {
	var out bytes.Buffer
	term := &Terminal{Out: &out}
	if err := term.EnableKittyKeys(KittyDisambiguate); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "\x1b[>1u\x1b[<u" {
		t.Fatalf("got %q", got)
	}
}

func TestMouseDragDisabledWithMouse(t *testing.T) {
	var out bytes.Buffer
	term := &Terminal{Out: &out}
	if err := term.EnableMouseDrag(); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	want := "\x1b[?1000h\x1b[?1006h\x1b[?1002h\x1b[?1002l\x1b[?1000l\x1b[?1006l"
	if got := out.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
