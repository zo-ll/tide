package term

import "io"

// EnableFocusReports asks the terminal to tell when it gets or loses the focus
// (mode 1004), which input.Events returns as an EventFocus. Close turns the
// reports off.
func (t *Terminal) EnableFocusReports() error {
	if t.focus {
		return nil
	}
	_, err := io.WriteString(t.Out, "\x1b[?1004h")
	t.focus = err == nil
	return err
}

// DisableFocusReports ends what EnableFocusReports started.
func (t *Terminal) DisableFocusReports() error {
	if !t.focus {
		return nil
	}
	t.focus = false
	_, err := io.WriteString(t.Out, "\x1b[?1004l")
	return err
}
