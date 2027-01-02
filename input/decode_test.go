package input

import (
	"math/rand/v2"
	"slices"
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
		{"alt+[ and a key", "\x1b[\x1b[D\x1b[\x03\x1b[\x7f\x1b[漢\x1b[<3\rx", "left ctrl+c backspace 漢 enter x"},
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

func TestDecodeColors(t *testing.T) {
	for in, want := range map[string]Color{
		"\x1b]11;rgb:c0c0/c0c0/c0c0\x1b\\":   {ColorBackground, 0xc0, 0xc0, 0xc0},
		"\x1b]10;rgb:00/80/ff\a":             {ColorForeground, 0, 0x80, 0xff},
		"\x1b]12;rgb:f/0/8\x1b\\":            {ColorCursor, 0xff, 0, 0x88},
		"\x1b]4;7;rgb:5050/1234/ffff\x1b\\":  {7, 0x50, 0x12, 0xff},
		"\x1b]11;rgba:c0c0/c0c0/c0c0/ffff\a": {ColorBackground, 0xc0, 0xc0, 0xc0},
	} {
		evs := decodeAll(t, in+"x")
		if len(evs) != 2 || evs[0].Kind != EventColor || evs[0].Color != want || evs[1].Key.Rune != 'x' {
			t.Errorf("%q: got %+v, want %+v and x", in, evs, want)
		}
	}
}

func TestDecodeName(t *testing.T) {
	evs := decodeAll(t, "\x1bP>|foot(1.25.0)\x1b\\x")
	if len(evs) != 2 || evs[0].Kind != EventName || evs[0].Name != "foot(1.25.0)" || evs[1].Key.Rune != 'x' {
		t.Errorf("got %+v", evs)
	}
	for in, want := range map[string]string{
		"\x1bP":       "alt+P",
		"\x1bPx":      "alt+P x",
		"\x1bP>x":     "alt+P > x",
		"\x1bP\x1b[A": "alt+P up",
	} {
		if got := keyStrings(decodeAll(t, in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// Other answers type nothing, and Alt+] stays a key.
func TestDecodeOSCIsNoText(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b]52;c;aGk=\x1b\\x":       "x",
		"\x1b]11;nonsense\ax":         "x",
		"\x1b]4;999;rgb:0/0/0\x1b\\x": "x",
		"\x1b]11;rgb:0/0\x1b[Ax":      "up x",
		"\x1b]":                       "alt+]",
		"\x1b]x":                      "alt+] x",
		"\x1b]\x1b[A":                 "alt+] up",
		"\x1b]2":                      "alt+] 2",
		"\x1b]12ab":                   "alt+] 1 2 a b",
		"\x1b];x":                     "alt+] ; x",
	} {
		if got := keyStrings(decodeAll(t, in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if evs := decodeAll(t, "\x1b[?997;2n"); len(evs) != 1 || evs[0].Kind != EventTheme {
		t.Errorf("a theme report: got %+v", evs)
	}
}

// The same with a terminal that stays open: a digit after Alt+] is a key when
// nothing more comes.
func TestDecodeAltBracketAndDigit(t *testing.T) {
	src := make(chan byte, 8)
	evs := Decode(src)
	for _, b := range []byte("\x1b]2") {
		src <- b
	}
	var got []Event
	for range 2 {
		select {
		case ev := <-evs:
			got = append(got, ev)
		case <-time.After(time.Second):
			t.Fatalf("only %q came", keyStrings(got))
		}
	}
	if s := keyStrings(got); s != "alt+] 2" {
		t.Errorf("got %q", s)
	}
}

func TestDecodeFocus(t *testing.T) {
	evs := decodeAll(t, "\x1b[Oa\x1b[I")
	if len(evs) != 3 || evs[0].Kind != EventFocus || evs[0].Focused || evs[1].Key.Rune != 'a' || evs[2].Kind != EventFocus || !evs[2].Focused {
		t.Errorf("got %+v", evs)
	}
}

// A terminal or a network can deliver a sequence in parts. The rest of it must
// not become text.
func TestDecodeSplitSequences(t *testing.T) {
	for _, parts := range [][2]string{
		{"\x1b[", "<35;40;12M"},
		{"\x1b[<35;4", "0;12M"},
		{"\x1b[", "I"},
		{"\x1b[", "dy"}, // shift+left of rxvt gives no event
		{"\x1b[?99", "7;1n"},
		{"\x1b[10", "8;5u"},
		{"\x1b]11;rgb:cc", "cc/cccc/cccc\x1b\\"},
		{"\x1b]11;rgb:cccc/cccc/cccc\x1b", "\\"},
		{"\xe6", "\xbc\xa2"},
	} {
		want := decodeAll(t, parts[0]+parts[1]+"x")
		src := make(chan byte, 64)
		evs := Decode(src)
		for _, b := range []byte(parts[0]) {
			src <- b
		}
		time.Sleep(3 * EscTimeout)
		for _, b := range []byte(parts[1] + "x") {
			src <- b
		}
		close(src)
		var got []Event
		for ev := range evs {
			got = append(got, ev)
		}
		if len(want) != 2 || !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", parts, got, want)
		}
	}
}

// Text that the user types a moment after Alt+[ is not part of a sequence.
func TestDecodeTextAfterAltBracket(t *testing.T) {
	src := make(chan byte, 8)
	evs := Decode(src)
	src <- 0x1b
	src <- '['
	time.Sleep(3 * EscTimeout)
	for _, b := range []byte("ls -") {
		src <- b
	}
	close(src)
	var got []Event
	for ev := range evs {
		got = append(got, ev)
	}
	if s := keyStrings(got); s != "l s space -" {
		t.Errorf("got %q", s)
	}
}

// With EscTimeout 0, a lone Escape comes at once.
func TestDecodeNoEscTimeout(t *testing.T) {
	old := EscTimeout
	EscTimeout = 0
	src := make(chan byte, 1)
	evs := Decode(src)
	src <- 0x1b
	select {
	case ev := <-evs:
		if ev.Key.Name != KeyEscape {
			t.Errorf("got %v, want escape", ev.Key)
		}
	case <-time.After(time.Second):
		t.Error("no escape")
	}
	close(src)
	for range evs { // the decoder reads EscTimeout until it ends
	}
	EscTimeout = old
}

// decodeFed feeds b to Decode in parts of the sizes that sizes gives, with a
// short pause before each part, and collects every event after the end. The
// pauses make the decoder wait for bytes with its timers.
func decodeFed(b string, sizes func() int) []Event {
	src := make(chan byte)
	evs := Decode(src)
	go func() {
		for len(b) > 0 {
			n := min(sizes(), len(b))
			time.Sleep(time.Millisecond)
			for i := range n {
				src <- b[i]
			}
			b = b[n:]
		}
		close(src)
	}()
	var got []Event
	for ev := range evs {
		got = append(got, ev)
	}
	return got
}

// The events are the same when the bytes are all there, when each one comes
// after a pause, and when they come in parts: a byte that is there takes no
// timer, but the same path.
func TestDecodeSameEventsBufferedAndFed(t *testing.T) {
	old := EscTimeout
	EscTimeout = 500 * time.Millisecond // longer than any pause, also on a slow machine
	defer func() { EscTimeout = old }()
	var mouse strings.Builder
	for i := range 20 {
		mouse.WriteString("\x1b[<" + []string{"0", "32", "35", "64", "65", "2"}[i%6] + ";" + strings.Repeat("1", 1+i%3) + ";7" + []string{"M", "m"}[i%2])
	}
	inputs := map[string]string{
		"text":            "aZ1 \r\t\x7f\x03",
		"escape at end":   "x\x1b",
		"two escapes":     "\x1b\x1b",
		"alt keys":        "\x1bx\x1bH\x1b\x01\x1b \x1b\x7f",
		"alt+O and ss3":   "\x1bOA\x1bOP\x1bOz\x1bO",
		"utf8":            "é漢😀",
		"partial utf8":    "a\xe6\xbc",
		"bad utf8":        "\xff\xc3x",
		"alt utf8":        "\x1bé",
		"mouse":           mouse.String(),
		"csi":             "\x1b[A\x1b[1;3C\x1b[1;5D\x1b[3~\x1b[5;2~\x1b[15~\x1b[Z\x1b[113;3u\x1b[13;2u\x1b[27u",
		"alt+[ and keys":  "\x1b[\x1b[D\x1b[\x03\x1b[\x7f\x1b[漢\x1b[<3\rx",
		"csi at end":      "\x1b[1;",
		"focus and theme": "\x1b[I\x1b[O\x1b[?997;1n",
		"osc colors":      "\x1b]11;rgb:c0c0/c0c0/c0c0\x07\x1b]4;1;rgb:ff/00/00\x1b\\\x1b]10;rgb:1/2/3\x1b\\",
		"osc not answer":  "\x1b]2x\x1b]",
		"osc then esc":    "\x1b]11;rgb:1/2/3\x1b[A",
		"osc at end":      "\x1b]11;rgb:1/2",
		"name":            "\x1bP>|foot(1.25.0)\x1b\\\x1bP>x\x1bP",
		"paste":           "\x1b[200~hi\x1b[A\n\x1b[201\x1b[201~x",
		"paste at end":    "\x1b[200~unfinished\x1b[20",
		"empty paste":     "\x1b[200~\x1b[201~",
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for name, in := range inputs {
		want := decodeAll(t, in)
		if got := decodeFed(in, func() int { return 1 }); !slices.Equal(got, want) {
			t.Errorf("%s, a byte at a time: got %v, want %v", name, got, want)
		}
		if got := decodeFed(in, func() int { return 1 + rng.IntN(7) }); !slices.Equal(got, want) {
			t.Errorf("%s, in parts: got %v, want %v", name, got, want)
		}
	}
}

// Bytes that are there take no timer: the allocations of a burst of mouse
// reports stay few for each report.
func TestDecodeBufferedNeedsNoTimer(t *testing.T) {
	var burst strings.Builder
	for i := range 200 {
		burst.WriteString("\x1b[<35;" + strings.Repeat("4", 1+i%3) + ";12M")
	}
	data := burst.String()
	allocs := testing.AllocsPerRun(5, func() {
		src := make(chan byte, len(data))
		for i := range len(data) {
			src <- data[i]
		}
		close(src)
		n := 0
		for range Decode(src) {
			n++
		}
		if n != 200 {
			t.Fatalf("%d events, want 200", n)
		}
	})
	if per := allocs / 200; per > 8 { // with a timer for each byte, about 35
		t.Errorf("%.1f allocations for each report", per)
	}
}
