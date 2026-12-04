package tide

import (
	"strconv"
	"strings"
	"time"
)

// Mods is a set of modifier keys.
type Mods uint8

const (
	ModShift Mods = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
)

// String joins the held modifiers with "+" in the order shift, ctrl, alt,
// super, such as "ctrl+alt". No modifiers is "".
func (m Mods) String() string {
	var p []string
	if m&ModShift != 0 {
		p = append(p, "shift")
	}
	if m&ModCtrl != 0 {
		p = append(p, "ctrl")
	}
	if m&ModAlt != 0 {
		p = append(p, "alt")
	}
	if m&ModSuper != 0 {
		p = append(p, "super")
	}
	return strings.Join(p, "+")
}

// modsFromParam decodes the xterm and kitty modifier parameter, 1 + bits.
func modsFromParam(v int) Mods {
	if v < 1 {
		return 0
	}
	b := v - 1
	var m Mods
	if b&1 != 0 {
		m |= ModShift
	}
	if b&2 != 0 {
		m |= ModAlt
	}
	if b&4 != 0 {
		m |= ModCtrl
	}
	if b&8 != 0 {
		m |= ModSuper
	}
	return m
}

// Key names for keys that type no text. A Key with an empty Name is a text
// key, and its Rune says which.
const (
	KeyEnter     = "enter"
	KeyTab       = "tab"
	KeyBackspace = "backspace"
	KeyEscape    = "escape"
	KeySpace     = "space"
	KeyUp        = "up"
	KeyDown      = "down"
	KeyLeft      = "left"
	KeyRight     = "right"
	KeyHome      = "home"
	KeyEnd       = "end"
	KeyInsert    = "insert"
	KeyDelete    = "delete"
	KeyPageUp    = "page-up"
	KeyPageDown  = "page-down"
	// Function keys are "f1" to "f12".
)

// Key is one key press.
//
// For a text key, Name is empty and Rune is the character, as the terminal
// sent it: shift+a is usually Rune 'A' with no ModShift, because legacy
// terminals fold shift into the character. With ctrl, Rune is the letter,
// such as 'c' for ctrl+c.
type Key struct {
	Name string
	Rune rune
	Mods Mods
}

// Text returns what the key types, or "" for a named key or a key held with
// ctrl, alt or super.
func (k Key) Text() string {
	if k.Mods&(ModCtrl|ModAlt|ModSuper) != 0 {
		return ""
	}
	if k.Name == KeySpace {
		return " "
	}
	if k.Name != "" {
		return ""
	}
	return string(k.Rune)
}

// String returns a readable form such as "ctrl+c", "alt+up" or "A".
func (k Key) String() string {
	name := k.Name
	if name == "" {
		name = string(k.Rune)
	}
	if m := k.Mods.String(); m != "" {
		return m + "+" + name
	}
	return name
}

// Mouse is one SGR mouse report.
type Mouse struct {
	// Button is 0 left, 1 middle, 2 right, or 8 to 11 for the extra
	// buttons (such as back and forward). Motion with no button held is 3.
	Button int
	X, Y   int // 0-based cell
	Press  bool
	Motion bool
	Wheel  int // vertical wheel: -1 up, +1 down; 0 for anything else
	WheelX int // horizontal wheel: -1 left, +1 right; 0 for anything else
	Mods   Mods
}

// EventKind says which field of an Event is set.
type EventKind int

const (
	EventKey EventKind = iota
	EventPaste
	EventMouse
)

// Event is one decoded unit of terminal input.
type Event struct {
	Kind  EventKind
	Key   Key
	Paste string
	Mouse Mouse
}

// EscTimeout is how long Decode waits after an ESC byte for the rest of a
// sequence before it reports a lone Escape key.
var EscTimeout = 25 * time.Millisecond

// Decode reads bytes from src and returns a channel of input events. It
// understands legacy keys, xterm modifier sequences, the kitty keyboard
// protocol's CSI u keys, SGR mouse reports and bracketed paste. The returned
// channel closes when src closes.
func Decode(src <-chan byte) <-chan Event {
	out := make(chan Event, 64)
	d := &decoder{in: src, out: out}
	go d.run()
	return out
}

// Events decodes this Input's bytes. Use either Events or Next on one Input,
// not both, because they take bytes from the same source.
func (in *Input) Events() <-chan Event { return Decode(in.ch) }

type decoder struct {
	in     <-chan byte
	out    chan<- Event
	buf    []byte
	closed bool
}

// next returns the next byte. With wait false, it gives up after EscTimeout.
func (d *decoder) next(wait bool) (byte, bool) {
	if len(d.buf) > 0 {
		b := d.buf[0]
		d.buf = d.buf[1:]
		return b, true
	}
	if d.closed {
		return 0, false
	}
	if wait {
		b, ok := <-d.in
		d.closed = !ok
		return b, ok
	}
	t := time.NewTimer(EscTimeout)
	defer t.Stop()
	select {
	case b, ok := <-d.in:
		d.closed = !ok
		return b, ok
	case <-t.C:
		return 0, false
	}
}

func (d *decoder) run() {
	defer close(d.out)
	for {
		b, ok := d.next(true)
		if !ok {
			return
		}
		if b == 0x1b {
			d.escape()
		} else {
			d.byteKey(b, 0)
		}
	}
}

func (d *decoder) key(name string, r rune, m Mods) {
	d.out <- Event{Kind: EventKey, Key: Key{Name: name, Rune: r, Mods: m}}
}

// byteKey decodes one byte that does not start an escape sequence. It reads
// the rest of a multi-byte UTF-8 rune.
func (d *decoder) byteKey(b byte, m Mods) {
	switch {
	case b == '\r' || b == '\n':
		d.key(KeyEnter, 0, m)
	case b == '\t':
		d.key(KeyTab, 0, m)
	case b == 0x7f || b == 0x08:
		d.key(KeyBackspace, 0, m)
	case b == 0:
		d.key(KeySpace, 0, m|ModCtrl)
	case b < 0x20:
		d.key("", rune(b+0x60), m|ModCtrl)
	case b == ' ':
		d.key(KeySpace, 0, m)
	case b < 0x80:
		d.key("", rune(b), m)
	default:
		n := 0
		switch {
		case b&0xe0 == 0xc0:
			n = 1
		case b&0xf0 == 0xe0:
			n = 2
		case b&0xf8 == 0xf0:
			n = 3
		}
		s := []byte{b}
		for i := 0; i < n; i++ {
			c, ok := d.next(false)
			if !ok {
				break
			}
			s = append(s, c)
		}
		for _, r := range string(s) {
			d.key("", r, m)
		}
	}
}

func (d *decoder) escape() {
	b, ok := d.next(false)
	if !ok {
		d.key(KeyEscape, 0, 0)
		return
	}
	switch b {
	case '[':
		d.csi()
	case 'O':
		c, ok := d.next(false)
		if !ok {
			d.key("", 'O', ModAlt)
			return
		}
		if name := ss3Name(c); name != "" {
			d.key(name, 0, 0)
		}
	case 0x1b:
		d.key(KeyEscape, 0, ModAlt)
	default:
		d.byteKey(b, ModAlt)
	}
}

func ss3Name(c byte) string {
	switch c {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	case 'H':
		return KeyHome
	case 'F':
		return KeyEnd
	case 'P':
		return "f1"
	case 'Q':
		return "f2"
	case 'R':
		return "f3"
	case 'S':
		return "f4"
	}
	return ""
}

var tildeNames = map[int]string{
	1: KeyHome, 2: KeyInsert, 3: KeyDelete, 4: KeyEnd, 5: KeyPageUp, 6: KeyPageDown,
	7: KeyHome, 8: KeyEnd, 11: "f1", 12: "f2", 13: "f3", 14: "f4", 15: "f5", 17: "f6",
	18: "f7", 19: "f8", 20: "f9", 21: "f10", 23: "f11", 24: "f12",
}

// kittyNames maps kitty CSI u key codes that type no text.
var kittyNames = map[int]string{
	27: KeyEscape, 13: KeyEnter, 9: KeyTab, 127: KeyBackspace, 32: KeySpace,
	57414: KeyEnter, // keypad enter
}

func (d *decoder) csi() {
	var seq []byte
	for len(seq) < 64 {
		c, ok := d.next(false)
		if !ok {
			return
		}
		seq = append(seq, c)
		if c >= 0x40 && c <= 0x7e {
			break
		}
	}
	if len(seq) == 0 {
		return
	}
	final := seq[len(seq)-1]
	body := string(seq[:len(seq)-1])

	if strings.HasPrefix(body, "<") && (final == 'M' || final == 'm') {
		d.mouse(body[1:], final == 'M')
		return
	}
	if body == "200" && final == '~' {
		d.paste()
		return
	}

	params := strings.Split(body, ";")
	num := func(i int) int {
		if i >= len(params) {
			return 0
		}
		n, _ := strconv.Atoi(strings.SplitN(params[i], ":", 2)[0])
		return n
	}
	m := modsFromParam(num(1))

	switch final {
	case 'A', 'B', 'C', 'D', 'H', 'F', 'P', 'Q', 'R', 'S':
		d.key(ss3Name(final), 0, m)
	case 'Z':
		d.key(KeyTab, 0, m|ModShift)
	case '~':
		if name, ok := tildeNames[num(0)]; ok {
			d.key(name, 0, m)
		}
	case 'u':
		code := num(0)
		if name, ok := kittyNames[code]; ok {
			d.key(name, 0, m)
		} else if code > 0 && code < 0x110000 {
			d.key("", rune(code), m)
		}
	}
}

func (d *decoder) paste() {
	end := "\x1b[201~"
	var sb []byte
	for {
		c, ok := d.next(true)
		if !ok {
			break
		}
		sb = append(sb, c)
		if len(sb) >= len(end) && string(sb[len(sb)-len(end):]) == end {
			sb = sb[:len(sb)-len(end)]
			break
		}
	}
	d.out <- Event{Kind: EventPaste, Paste: string(sb)}
}

func (d *decoder) mouse(body string, press bool) {
	p := strings.Split(body, ";")
	if len(p) != 3 {
		return
	}
	btn, _ := strconv.Atoi(p[0])
	x, _ := strconv.Atoi(p[1])
	y, _ := strconv.Atoi(p[2])
	ev := Mouse{X: x - 1, Y: y - 1, Press: press, Motion: btn&32 != 0}
	if btn&4 != 0 {
		ev.Mods |= ModShift
	}
	if btn&8 != 0 {
		ev.Mods |= ModAlt
	}
	if btn&16 != 0 {
		ev.Mods |= ModCtrl
	}
	// Bits 0-1 pick the button within a group: bit 6 selects the wheel
	// group (up, down, left, right), bit 7 the extra buttons 8 to 11.
	low := btn & 3
	switch {
	case btn&128 != 0:
		ev.Button = 8 + low
	case btn&64 != 0:
		switch low {
		case 0:
			ev.Wheel = -1
		case 1:
			ev.Wheel = 1
		case 2:
			ev.WheelX = -1
		case 3:
			ev.WheelX = 1
		}
	default:
		ev.Button = low
	}
	d.out <- Event{Kind: EventMouse, Mouse: ev}
}
