// Package term controls the host terminal: raw mode, the alternate screen,
// mouse and kitty keyboard reports, the size, and style sequences.
package term

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync/atomic"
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
	altSaved  bool // the terminal saved its own alternate scroll mode
	theme     bool
	focus     bool
	size      atomic.Pointer[Size] // nil until the first refreshSize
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

// Close turns off all that the methods of t turned on. If t is in the alternate
// screen, it also shows the cursor and resets its shape, because a fullscreen
// app changes them. The reset selects the default shape of the terminal; xterm
// selects a block, also if its configuration has another shape. A second call
// does nothing.
func (t *Terminal) Close() error {
	var err error
	if t.kitty {
		if e := t.DisableKittyKeys(); err == nil && e != nil {
			err = e
		}
	}
	if t.theme {
		if e := t.DisableThemeReports(); err == nil && e != nil {
			err = e
		}
	}
	if t.focus {
		if e := t.DisableFocusReports(); err == nil && e != nil {
			err = e
		}
	}
	if t.mouse {
		if e := t.DisableMouse(); err == nil && e != nil {
			err = e
		}
	}
	if t.altSaved {
		// Many terminals have this mode on by default: do not turn it off.
		t.altSaved, t.altScroll = false, false
		if _, e := io.WriteString(t.Out, "\x1b[?1007r"); err == nil && e != nil {
			err = e
		}
	}
	if t.alt {
		if _, e := io.WriteString(t.Out, "\x1b[0 q\x1b[?25h"); err == nil && e != nil {
			err = e
		}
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

// EnableAltScroll asks terminals to translate wheel movement in the alternate
// screen into cursor-key events. Unlike full mouse tracking, it preserves the
// terminal's native click-and-drag text selection behavior. Close restores the
// mode that the terminal had before.
func (t *Terminal) EnableAltScroll() error {
	if t.altScroll {
		return nil
	}
	if t.mouse {
		if err := t.DisableMouse(); err != nil {
			return err
		}
	}
	seq := "\x1b[?1007h"
	if !t.altSaved {
		seq = "\x1b[?1007s" + seq
	}
	_, err := io.WriteString(t.Out, seq)
	t.altScroll = err == nil
	t.altSaved = t.altSaved || err == nil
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
func (t *Terminal) refreshSize() Size {
	rows, cols := terminalSize(t.In)
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	size := Size{Rows: rows, Cols: cols}
	t.size.Store(&size)
	return size
}

// Size returns the cached size. It is safe to call while WatchResize runs,
// also from its redraw callback.
func (t *Terminal) Size() Size {
	if size := t.size.Load(); size != nil {
		return *size
	}
	return t.refreshSize()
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
