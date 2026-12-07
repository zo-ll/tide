package term

import (
	"io"
	"strings"
)

// Notify asks the terminal for a desktop notification (OSC 777). Terminals that
// do not know it ignore it, and some show none while they have the focus. The
// title can hold no semicolon, so Notify puts a comma in its place. It removes
// control characters from both texts.
func Notify(w io.Writer, title, body string) error {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < 0x20 || r >= 0x7f && r < 0xa0 {
				return -1
			}
			return r
		}, s)
	}
	_, err := io.WriteString(w, "\x1b]777;notify;"+strings.ReplaceAll(clean(title), ";", ",")+";"+clean(body)+"\x1b\\")
	return err
}
