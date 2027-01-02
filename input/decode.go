package input

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

// EscTimeout is how long Decode waits after an ESC byte for the rest of a
// sequence before it reports a lone Escape key.
var EscTimeout = 25 * time.Millisecond

// seqTimeout is how long Decode waits for the rest of a sequence when no key
// can look like its start. A terminal, a pipe or a network can deliver one
// sequence in parts, and the rest of it must not become text.
const seqTimeout = time.Second

// noTimeout makes next wait until a byte comes.
const noTimeout time.Duration = -1

// Decode reads bytes from src and returns a channel of input events. It
// understands legacy keys, xterm modifier sequences, the kitty keyboard
// protocol's CSI u keys, SGR mouse reports, bracketed paste, and answers about
// colors. The returned channel closes when src closes.
func Decode(src <-chan byte) <-chan Event {
	return decode(src, nil)
}

// An Input can already have bytes in src when Events is called. Drain
// them before taking whole reads. Decode uses only src.
func decode(src <-chan byte, reads <-chan []byte) <-chan Event {
	out := make(chan Event, 64)
	d := &decoder{in: src, reads: reads, out: out}
	go d.run()
	return out
}

type decoder struct {
	in     <-chan byte
	reads  <-chan []byte
	out    chan<- Event
	buf    []byte // bytes put back by csi or osc, before the rest of chunk
	chunk  []byte // unread part of a whole read, owned until the next receive
	closed bool
}

// next returns the next byte. It gives up after the time wait.
func (d *decoder) next(wait time.Duration) (byte, bool) {
	if len(d.buf) > 0 {
		b := d.buf[0]
		d.buf = d.buf[1:]
		return b, true
	}
	if d.closed {
		return 0, false
	}
	if d.in != nil {
		b, ok, closed := receive(d.in, wait)
		if !closed || d.reads == nil {
			d.closed = closed
			return b, ok
		}
		d.in = nil // the pump switched from bytes to whole reads
	}
	if len(d.chunk) == 0 {
		var ok bool
		d.chunk, ok, d.closed = receive(d.reads, wait)
		if !ok {
			return 0, false
		}
	}
	b := d.chunk[0]
	d.chunk = d.chunk[1:]
	return b, true
}

// receive distinguishes a timeout from a closed channel, for both bytes
// and whole reads. A value that is already there needs no timer.
func receive[T any](ch <-chan T, wait time.Duration) (v T, ok, closed bool) {
	if wait == noTimeout {
		v, ok = <-ch
		return v, ok, !ok
	}
	select {
	case v, ok = <-ch:
		return v, ok, !ok
	default:
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case v, ok = <-ch:
		return v, ok, !ok
	case <-t.C:
	}
	select { // the value can be there too, if the process did not run for a time
	case v, ok = <-ch:
		return v, ok, !ok
	default:
		return v, false, false
	}
}

func (d *decoder) run() {
	defer close(d.out)
	for {
		b, ok := d.next(noTimeout)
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
			c, ok := d.next(seqTimeout)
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
	b, ok := d.next(EscTimeout)
	if !ok {
		d.key(KeyEscape, 0, 0)
		return
	}
	switch b {
	case '[':
		d.csi()
	case 'O':
		c, ok := d.next(EscTimeout)
		if !ok {
			d.key("", 'O', ModAlt)
			return
		}
		if name := ss3Name(c); name != "" {
			d.key(name, 0, 0)
		}
	case ']':
		d.osc()
	case 'P':
		d.dcs()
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

// csi reads the rest of a sequence after ESC [. Alt+[ starts with the same two
// bytes, and then the next byte can be a key that the user typed.
func (d *decoder) csi() {
	var seq []byte
	for len(seq) < 64 {
		c, ok := d.next(EscTimeout)
		late := !ok
		if late {
			if c, ok = d.next(seqTimeout); !ok {
				return
			}
		}
		start := c == '<' || c == '?' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' ||
			c >= 'a' && c <= 'd' // shift+arrow of rxvt
		if c < 0x20 || c > 0x7e || late && len(seq) == 0 && !start {
			d.buf = append([]byte{c}, d.buf...)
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

	if strings.HasPrefix(body, "?997;") && final == 'n' {
		d.out <- Event{Kind: EventTheme}
		return
	}

	if body == "" && (final == 'I' || final == 'O') {
		d.out <- Event{Kind: EventFocus, Focused: final == 'I'}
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

// maxOSC is the length of the longest answer that rest reads, in bytes.
const maxOSC = 4096

// osc reads an OSC sequence, the answer to a question. Alt+] starts with the
// same two bytes, so it is an answer only if a number and a semicolon follow.
// Otherwise the bytes are keys that the user typed.
func (d *decoder) osc() {
	var seq []byte
	for {
		c, ok := d.next(EscTimeout)
		if ok {
			seq = append(seq, c)
		}
		if ok && c >= '0' && c <= '9' && len(seq) < 8 {
			continue
		}
		if ok && c == ';' && len(seq) > 1 {
			break
		}
		d.key("", ']', ModAlt)
		d.buf = append(seq, d.buf...)
		return
	}
	if c, ok := parseColor(d.rest(seq)); ok {
		d.out <- Event{Kind: EventColor, Color: c}
	}
}

// dcs reads a DCS sequence, the answer to term.QueryName. Alt+Shift+P starts
// with the same two bytes, so it is an answer only if ">|" follows.
func (d *decoder) dcs() {
	var seq []byte
	for _, want := range []byte(">|") {
		c, ok := d.next(EscTimeout)
		if ok {
			seq = append(seq, c)
		}
		if !ok || c != want {
			d.key("", 'P', ModAlt)
			d.buf = append(seq, d.buf...)
			return
		}
	}
	d.out <- Event{Kind: EventName, Name: d.rest(nil)}
}

// rest reads the rest of an OSC or DCS sequence after seq, and returns both
// without the end.
func (d *decoder) rest(seq []byte) string {
	for len(seq) < maxOSC {
		c, ok := d.next(seqTimeout)
		if !ok || c == 0x07 {
			break
		}
		if c == 0x1b {
			if c, ok := d.next(seqTimeout); ok && c != '\\' { // not the end: a new sequence
				d.buf = append([]byte{0x1b, c}, d.buf...)
			}
			break
		}
		seq = append(seq, c)
	}
	return string(seq)
}

// parseColor reads the answer to OSC 4, 10, 11 or 12, such as
// "11;rgb:c0c0/c0c0/c0c0" or "4;1;rgb:ff/00/00".
func parseColor(s string) (c Color, ok bool) {
	num, rest, _ := strings.Cut(s, ";")
	switch num {
	case "4":
		num, rest, _ = strings.Cut(rest, ";")
		i, err := strconv.Atoi(num)
		if err != nil || i < 0 || i > 255 {
			return c, false
		}
		c.Index = i
	case "10":
		c.Index = ColorForeground
	case "11":
		c.Index = ColorBackground
	case "12":
		c.Index = ColorCursor
	default:
		return c, false
	}
	kind, value, _ := strings.Cut(rest, ":")
	parts := strings.Split(value, "/")
	if !(kind == "rgb" && len(parts) == 3 || kind == "rgba" && len(parts) == 4) {
		return c, false
	}
	for i, p := range []*uint8{&c.R, &c.G, &c.B} {
		n, err := strconv.ParseUint(parts[i], 16, 16)
		if err != nil {
			return c, false
		}
		// One to four digits stand for a share of the largest such number.
		top := uint64(1)<<(4*len(parts[i])) - 1
		*p = uint8((n*255 + top/2) / top)
	}
	return c, true
}

// paste consumes through the first end marker or EOF. Only a '~' can
// complete the marker. Check the accumulated suffix so that the marker
// can straddle any number of reads. Leave following keys in chunk.
func (d *decoder) paste() {
	const end = "\x1b[201~"
	var sb strings.Builder
	for {
		if len(d.chunk) > 0 && len(d.buf) == 0 {
			i := bytes.IndexByte(d.chunk, '~')
			if i < 0 {
				sb.Write(d.chunk)
				d.chunk = nil
				continue
			}
			sb.Write(d.chunk[:i+1])
			d.chunk = d.chunk[i+1:]
		} else {
			b, ok := d.next(noTimeout)
			if !ok {
				break
			}
			sb.WriteByte(b)
			if b != '~' {
				continue
			}
		}
		if strings.HasSuffix(sb.String(), end) {
			break
		}
	}
	d.out <- Event{Kind: EventPaste, Paste: strings.TrimSuffix(sb.String(), end)}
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
