// Command tidekeys shows what the terminal sends for each input, and the event
// that tide makes of it: keys, mouse, paste and focus. It is also a short
// example of a tide app.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/term"
	"github.com/zo-ll/tide/widget"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tidekeys:", err)
		os.Exit(1)
	}
}

func run() error {
	if !term.IsTerminal(os.Stdin) || !term.IsTerminal(os.Stdout) {
		return fmt.Errorf("the input and the output must be a terminal")
	}
	t, err := term.OpenFullscreen(os.Stdin, os.Stdout, term.Fullscreen{
		MouseDrag:    true,
		KittyKeys:    term.KittyDisambiguate,
		FocusReports: true,
	})
	if err != nil {
		return err
	}
	defer t.Close()

	resize := make(chan struct{}, 1)
	defer t.WatchResize(func() {
		select {
		case resize <- struct{}{}:
		default: // a redraw already waits
		}
	})()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGHUP)

	units := make(chan string)
	go split(input.NewInput(t.In).C(), units)

	a := app{kitty: true}
	var prev *screen.Frame
	for {
		size := t.Size()
		f := screen.NewFrame(size.Cols, size.Rows)
		a.draw(f)
		term.BeginSync(t.Out)
		err := f.Flush(t.Out, prev)
		term.EndSync(t.Out)
		if err != nil {
			return err
		}
		prev = f

		select {
		case <-resize:
			prev = nil // the terminal can have changed any cell
		case <-stop:
			return nil
		case raw, ok := <-units:
			if !ok || a.input(raw) {
				return nil
			}
			if a.kitty {
				err = t.EnableKittyKeys(term.KittyDisambiguate)
			} else {
				err = t.DisableKittyKeys()
			}
			if err != nil {
				return err
			}
		}
	}
}

// maxLines is the number of inputs that app keeps.
const maxLines = 1000

// app is the state of the program.
type app struct {
	lines []line
	kitty bool
	quit  *widget.Confirm // not nil while the question is open
}

// line is one input: the bytes, and what tide makes of them.
type line struct{ raw, event string }

// input handles the bytes of one input, and tells whether the program stops.
func (a *app) input(raw string) (done bool) {
	events := decode(raw)
	if a.quit != nil {
		for _, ev := range events {
			if ev.Kind != input.EventKey {
				continue
			}
			if done, yes := a.quit.Key(ev.Key); done {
				a.quit = nil
				return yes
			}
		}
		return false
	}
	if len(events) == 0 {
		a.lines = append(a.lines, line{raw, "no event"})
	}
	for _, ev := range events {
		a.lines = append(a.lines, line{raw, describe(ev)})
		if ev.Kind != input.EventKey {
			continue
		}
		switch ev.Key.String() {
		case "f2":
			a.kitty = !a.kitty
		case "ctrl+c":
			a.quit = &widget.Confirm{Question: "Stop tidekeys?"}
		}
	}
	if n := len(a.lines) - maxLines; n > 0 {
		a.lines = a.lines[n:]
	}
	return false
}

func (a *app) draw(f *screen.Frame) {
	const bold, dim = "\x1b[1m", "\x1b[2m"
	kitty := "off"
	if a.kitty {
		kitty = "on"
	}
	f.Text(0, 0, "Kitty keyboard protocol: "+kitty+"   F2 switches it   Ctrl+C stops", bold)
	split := f.Cols / 2
	f.Text(0, 1, "Bytes", dim)
	f.Text(split, 1, "Event", dim)
	lines := a.lines[max(0, len(a.lines)-max(0, f.Rows-2)):]
	for i, l := range lines {
		f.Text(0, 2+i, strconv.QuoteToASCII(l.raw), "")
		// The event goes over the end of long bytes, with a space before it.
		f.Fill(split-1, 2+i, f.Cols-split+1, 1, screen.Cell{})
		f.Text(split, 2+i, l.event, "")
	}
	if a.quit != nil {
		a.quit.Draw(f)
	}
}

// decode returns the events that tide makes of the bytes of one input.
func decode(raw string) []input.Event {
	src := make(chan byte, len(raw))
	for i := range len(raw) {
		src <- raw[i]
	}
	close(src)
	var events []input.Event
	for ev := range input.Decode(src) {
		events = append(events, ev)
	}
	return events
}

// describe returns a readable form of ev.
func describe(ev input.Event) string {
	switch ev.Kind {
	case input.EventKey:
		s := "key " + ev.Key.String()
		if ev.Key.Name == "" {
			s += fmt.Sprintf(" (%U)", ev.Key.Rune)
		}
		return s
	case input.EventPaste:
		return "paste " + strconv.Quote(ev.Paste)
	case input.EventMouse:
		m := ev.Mouse
		s := "mouse "
		if mods := m.Mods.String(); mods != "" {
			s += mods + "+"
		}
		switch {
		case m.Wheel != 0 || m.WheelX != 0:
			s += fmt.Sprintf("wheel %d,%d", m.WheelX, m.Wheel)
		case m.Motion:
			s += fmt.Sprintf("button %d moved", m.Button)
		case m.Press:
			s += fmt.Sprintf("button %d pressed", m.Button)
		default:
			s += fmt.Sprintf("button %d released", m.Button)
		}
		return s + fmt.Sprintf(" at %d,%d", m.X, m.Y)
	case input.EventFocus:
		if ev.Focused {
			return "focus gained"
		}
		return "focus lost"
	}
	return fmt.Sprintf("event of kind %d", ev.Kind)
}
