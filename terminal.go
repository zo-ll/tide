// Package tide is a minimal async terminal toolkit for fullscreen TUI apps.
//
// It provides Terminal (raw/alt/mouse mode, size cache + SIGWINCH),
// Input (channel-based byte reader), ReadEscape/EscapeKind (arrow + SGR
// mouse parsing), draw helpers (WriteClipped, DrawBox, WrapPlain,
// HeaderLine), Frame, widgets (Picker, Prompt, Confirm), and Viewport
// (scroll window with clamping).
//
// tide is not a framework, not a line editor, and has no app scaffold.
// Its only consumer is trex.
package tide

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

type Size struct {
	Rows int
	Cols int
}

type Terminal struct {
	In        *os.File
	Out       io.Writer
	rawState  *syscall.Termios
	raw       bool
	alt       bool
	mouse     bool
	kitty     bool
	drag      bool
	altScroll bool
	size      Size
	hasSize   bool
}

func Open(in *os.File, out io.Writer) (*Terminal, error) {
	if in == nil {
		return nil, fmt.Errorf("nil input terminal")
	}
	if out == nil {
		return nil, fmt.Errorf("nil output terminal")
	}
	t := &Terminal{In: in, Out: out}
	t.refreshSize()
	return t, nil
}

// IsTerminal reports whether f refers to a terminal device.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func (t *Terminal) Close() error {
	var err error
	if t.kitty {
		if e := t.DisableKittyKeys(); err == nil && e != nil {
			err = e
		}
	}
	if t.mouse {
		if e := t.DisableMouse(); err == nil && e != nil {
			err = e
		}
	}
	if t.altScroll {
		if e := t.DisableAltScroll(); err == nil && e != nil {
			err = e
		}
	}
	if t.alt {
		if e := t.LeaveAltScreen(); err == nil && e != nil {
			err = e
		}
	}
	if t.raw {
		if e := t.LeaveRaw(); err == nil && e != nil {
			err = e
		}
	}
	return err
}

func (t *Terminal) EnterRaw() error {
	if t.raw {
		return nil
	}
	state, err := getTermios(t.In)
	if err != nil {
		return err
	}
	if state == nil {
		// Not a terminal; nothing to configure.
		t.raw = true
		_, _ = io.WriteString(t.Out, "\x1b[?2004h")
		return nil
	}
	// Save a copy before modifying state in place.
	saved := *state
	t.rawState = &saved

	state.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK |
		syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	state.Oflag &^= syscall.OPOST
	state.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	state.Cflag &^= syscall.CSIZE | syscall.PARENB
	state.Cflag |= syscall.CS8
	state.Cc[syscall.VMIN] = 1
	state.Cc[syscall.VTIME] = 0

	if err := setTermios(t.In, state); err != nil {
		return err
	}
	t.raw = true
	_, _ = io.WriteString(t.Out, "\x1b[?2004h")
	return nil
}

func (t *Terminal) LeaveRaw() error {
	if !t.raw {
		return nil
	}
	_, _ = io.WriteString(t.Out, "\x1b[?2004l")
	t.raw = false
	if t.rawState == nil {
		return nil
	}
	return setTermios(t.In, t.rawState)
}

func (t *Terminal) EnterAltScreen() error {
	if t.alt {
		return nil
	}
	_, err := io.WriteString(t.Out, "\x1b[?1049h\x1b[H\x1b[2J")
	t.alt = err == nil
	return err
}

func (t *Terminal) LeaveAltScreen() error {
	if !t.alt {
		return nil
	}
	t.alt = false
	_, err := io.WriteString(t.Out, "\x1b[?1049l")
	return err
}

func (t *Terminal) EnableMouse() error {
	if t.mouse {
		return nil
	}
	if t.altScroll {
		if err := t.DisableAltScroll(); err != nil {
			return err
		}
	}
	_, err := io.WriteString(t.Out, "\x1b[?1000h\x1b[?1006h")
	t.mouse = err == nil
	return err
}

func (t *Terminal) DisableMouse() error {
	if !t.mouse {
		return nil
	}
	t.mouse = false
	seq := "\x1b[?1000l\x1b[?1006l"
	if t.drag {
		seq = "\x1b[?1002l" + seq
		t.drag = false
	}
	_, err := io.WriteString(t.Out, seq)
	return err
}

// EnableMouseDrag adds motion reports while a button is held (mode 1002),
// so an app sees drags, such as a text selection. It enables the mouse
// first if needed. DisableMouse and Close turn both off.
func (t *Terminal) EnableMouseDrag() error {
	if err := t.EnableMouse(); err != nil {
		return err
	}
	if t.drag {
		return nil
	}
	_, err := io.WriteString(t.Out, "\x1b[?1002h")
	t.drag = err == nil
	return err
}

// EnableAltScroll asks terminals to translate wheel movement in the alternate
// screen into cursor-key events. Unlike full mouse tracking, it preserves the
// terminal's native click-and-drag text selection behavior.
// Kitty keyboard protocol flags for EnableKittyKeys.
const (
	// KittyDisambiguate makes ESC, alt+key and ctrl+key arrive as CSI u
	// sequences, so a lone Escape no longer looks like the start of one.
	KittyDisambiguate = 1
	// KittyReportEvents adds key repeat and release events.
	KittyReportEvents = 2
	// KittyReportAlternates adds the shifted and base-layout keys.
	KittyReportAlternates = 4
	// KittyReportAll sends every key as an escape code, text keys too.
	KittyReportAll = 8
	// KittyReportText adds the text a key types to its escape code.
	KittyReportText = 16
)

// EnableKittyKeys pushes the kitty keyboard protocol flags onto the
// terminal's stack. Terminals without the protocol ignore it, and Decode
// reads both encodings. Close pops the flags again.
func (t *Terminal) EnableKittyKeys(flags int) error {
	if t.kitty {
		return nil
	}
	_, err := fmt.Fprintf(t.Out, "\x1b[>%du", flags)
	t.kitty = err == nil
	return err
}

// DisableKittyKeys pops the flags that EnableKittyKeys pushed.
func (t *Terminal) DisableKittyKeys() error {
	if !t.kitty {
		return nil
	}
	t.kitty = false
	_, err := io.WriteString(t.Out, "\x1b[<u")
	return err
}

func (t *Terminal) EnableAltScroll() error {
	if t.altScroll {
		return nil
	}
	if t.mouse {
		if err := t.DisableMouse(); err != nil {
			return err
		}
	}
	_, err := io.WriteString(t.Out, "\x1b[?1007h")
	t.altScroll = err == nil
	return err
}

func (t *Terminal) DisableAltScroll() error {
	if !t.altScroll {
		return nil
	}
	t.altScroll = false
	_, err := io.WriteString(t.Out, "\x1b[?1007l")
	return err
}

// refreshSize queries the terminal size via ioctl and caches it. Call on Open
// and on SIGWINCH; Size() returns the cached value without a syscall.
func (t *Terminal) refreshSize() {
	rows, cols := terminalSize(t.In)
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	t.size = Size{Rows: rows, Cols: cols}
	t.hasSize = true
}

func (t *Terminal) Size() Size {
	if t.hasSize {
		return t.size
	}
	t.refreshSize()
	return t.size
}

// WatchResize refreshes the cached terminal size on SIGWINCH and calls redraw
// (which may be nil) after each update. Returns a stop function. This keeps
// Size() cheap (no per-render stty subprocess) while staying correct on resize.
func (t *Terminal) WatchResize(redraw func()) func() {
	ch := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(ch, syscall.SIGWINCH)
	go func() {
		for {
			select {
			case <-ch:
				t.refreshSize()
				if redraw != nil {
					redraw()
				}
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(ch)
		close(done)
	}
}

func HideCursor(w io.Writer)           { _, _ = io.WriteString(w, "\x1b[?25l") }
func ShowCursor(w io.Writer)           { _, _ = io.WriteString(w, "\x1b[?25h") }
func ClearScreen(w io.Writer)          { _, _ = io.WriteString(w, "\x1b[H\x1b[2J") }
func MoveTo(w io.Writer, row, col int) { _, _ = fmt.Fprintf(w, "\x1b[%d;%dH", row, col) }
func ClearLine(w io.Writer)            { _, _ = io.WriteString(w, "\x1b[2K") }

// SetClipboard asks the terminal to put text on the system clipboard (OSC
// 52). It works over SSH too, where the terminal allows it.
func SetClipboard(w io.Writer, text string) {
	_, _ = io.WriteString(w, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x1b\\")
}

func Dim(text string) string               { return dim(text) }
func Warn(text string) string              { return "\x1b[33m" + text + "\x1b[0m" }
func Command(text string) string           { return "\x1b[36m" + text + "\x1b[0m" }
func DisplayWidth(text string) int         { return displayWidth(text) }
func Wrap(text string, width int) []string { return wrapLineFromRunes([]rune(text), width) }
