package term

import (
	"io"
	"strconv"
	"strings"
)

// QueryColors asks the terminal for the first 16 palette colors, the text
// color, the cursor color and, last, the background color. A terminal that
// knows a question answers it in that order, and input.Events returns each
// answer as an EventColor. Other terminals do not answer.
func QueryColors(w io.Writer) error {
	var sb strings.Builder
	for i := range 16 {
		sb.WriteString("\x1b]4;" + strconv.Itoa(i) + ";?\x1b\\")
	}
	for _, n := range []string{"10", "12", "11"} {
		sb.WriteString("\x1b]" + n + ";?\x1b\\")
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// EnableThemeReports asks the terminal to tell when it changes its colors
// (mode 2031), which input.Events returns as an EventTheme. Ask for the new
// colors with QueryColors then. Close turns the reports off.
func (t *Terminal) EnableThemeReports() error {
	if t.theme {
		return nil
	}
	_, err := io.WriteString(t.Out, "\x1b[?2031h")
	t.theme = err == nil
	return err
}

// DisableThemeReports ends what EnableThemeReports started.
func (t *Terminal) DisableThemeReports() error {
	if !t.theme {
		return nil
	}
	t.theme = false
	_, err := io.WriteString(t.Out, "\x1b[?2031l")
	return err
}
