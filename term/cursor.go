package term

import (
	"encoding/base64"
	"fmt"
	"io"
)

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
