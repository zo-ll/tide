package widget

import (
	"strings"
	"unicode"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
)

// Field is a one-line text input that an app puts in its own layout, such as a
// search line or a form. The zero value is an empty field.
type Field struct {
	before, after string // the text on each side of the cursor
}

// NewField returns a field with initial text and the cursor at its end.
func NewField(initial string) *Field { return &Field{before: initial} }

// Text returns the text of the field.
func (fd *Field) Text() string { return fd.before + fd.after }

// Key handles a key that edits the text or moves the cursor, and tells whether
// it did. The app handles the other keys, such as Enter, Tab and Escape.
//
// The keys are the typed text, Left, Right, Home, End, Backspace and Delete,
// and as in readline: Ctrl+A and Ctrl+E move to the start and the end, Ctrl+U
// deletes the text before the cursor, and Ctrl+W deletes the word before it.
// A character of several runes counts as one, as in text.Grapheme.
func (fd *Field) Key(k input.Key) bool {
	switch {
	case k.Name == input.KeyLeft:
		rest, ch := cutLast(fd.before)
		fd.before, fd.after = rest, ch+fd.after
	case k.Name == input.KeyRight:
		ch, _ := text.Grapheme(fd.after)
		fd.before, fd.after = fd.before+ch, fd.after[len(ch):]
	case k.Name == input.KeyHome || k.Mods&input.ModCtrl != 0 && k.Rune == 'a':
		fd.before, fd.after = "", fd.Text()
	case k.Name == input.KeyEnd || k.Mods&input.ModCtrl != 0 && k.Rune == 'e':
		fd.before, fd.after = fd.Text(), ""
	case k.Mods == input.ModCtrl && k.Rune == 'u':
		fd.before = ""
	case k.Mods == input.ModCtrl && k.Rune == 'w':
		s := strings.TrimRightFunc(fd.before, unicode.IsSpace)
		fd.before = strings.TrimRightFunc(s, func(r rune) bool { return !unicode.IsSpace(r) })
	case k.Name == input.KeyBackspace:
		fd.before, _ = cutLast(fd.before)
	case k.Name == input.KeyDelete:
		ch, _ := text.Grapheme(fd.after)
		fd.after = fd.after[len(ch):]
	case k.Text() != "":
		fd.before += k.Text()
	default:
		return false
	}
	return true
}

// Paste inserts pasted text, such as Event.Paste, at the cursor. Each line
// break becomes a space, and other control characters are dropped.
func (fd *Field) Paste(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	fd.before += strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// Draw draws the field in w cells of f from x, y, in style sgr, and returns
// where the cursor is. Give it to f.Cursor if the field has the focus. A text
// wider than the field scrolls, so the cursor stays in view.
func (fd *Field) Draw(f *screen.Frame, x, y, w int, sgr string) screen.Cursor {
	if w <= 0 {
		return screen.Cursor{}
	}
	before := fd.before
	width := text.DisplayWidth(before)
	for width > w-1 { // the cursor can be after the text
		ch, cw := text.Grapheme(before)
		before = before[len(ch):]
		width -= cw
	}
	f.Fill(x, y, w, 1, screen.Cell{SGR: sgr})
	f.Text(x, y, fit(before+fd.after, w), sgr)
	return screen.Cursor{Visible: true, X: x + width, Y: y, Shape: screen.CursorBar}
}
