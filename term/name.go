package term

import "io"

// QueryName asks the terminal for its name (XTVERSION). input.Events returns
// the answer as an EventName. A terminal that does not know the question does
// not answer.
func QueryName(w io.Writer) error {
	_, err := io.WriteString(w, "\x1b[>q")
	return err
}
