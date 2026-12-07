package widget

import (
	"strings"
	"unicode"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
)

// Prompt is a one-line text input.
type Prompt struct {
	Title, Label  string
	before, after string // the text on each side of the cursor
}

// NewPrompt returns a prompt with initial text and the cursor at its end.
func NewPrompt(title, label, initial string) *Prompt {
	return &Prompt{Title: title, Label: label, before: initial}
}

// Key handles a key. When done, ok tells whether the user confirmed; Text
// returns the text. As in readline, Ctrl+U deletes the text before the
// cursor and Ctrl+W deletes the word before the cursor. The arrows and
// Backspace take a character of several runes as one, as text.Grapheme does.
func (p *Prompt) Key(k input.Key) (done, ok bool) {
	switch {
	case k.Name == input.KeyEnter:
		return true, true
	case k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == input.KeyLeft:
		rest, ch := cutLast(p.before)
		p.before, p.after = rest, ch+p.after
	case k.Name == input.KeyRight:
		ch, _ := text.Grapheme(p.after)
		p.before, p.after = p.before+ch, p.after[len(ch):]
	case k.Name == input.KeyHome || k.Mods&input.ModCtrl != 0 && k.Rune == 'a':
		p.before, p.after = "", p.Text()
	case k.Name == input.KeyEnd || k.Mods&input.ModCtrl != 0 && k.Rune == 'e':
		p.before, p.after = p.Text(), ""
	case k.Mods == input.ModCtrl && k.Rune == 'u':
		p.before = ""
	case k.Mods == input.ModCtrl && k.Rune == 'w':
		s := strings.TrimRightFunc(p.before, unicode.IsSpace)
		p.before = strings.TrimRightFunc(s, func(r rune) bool { return !unicode.IsSpace(r) })
	case k.Name == input.KeyBackspace:
		p.before, _ = cutLast(p.before)
	case k.Text() != "":
		p.before += k.Text()
	}
	return false, false
}

// Text returns the text typed so far.
func (p *Prompt) Text() string { return p.before + p.after }

// Draw draws the prompt in the middle of f and places the cursor in it. A
// text wider than the field scrolls, so the cursor stays in view.
func (p *Prompt) Draw(f *screen.Frame) {
	x, y, w, _ := modalBox(f, 80, 3, p.Title)
	field := w - text.DisplayWidth(p.Label) - 1 // the cursor may sit after the text
	before := p.before
	for before != "" && text.DisplayWidth(before) > field {
		ch, _ := text.Grapheme(before)
		before = before[len(ch):]
	}
	tx := f.Text(x, y, fit(p.Label, w), "")
	f.Text(tx, y, fit(before+p.after, max(field, 0)), "")
	f.Text(x, y+2, fit("Enter confirms, Esc cancels", w), "")
	if field > 0 {
		f.Cursor = screen.Cursor{Visible: true, X: tx + text.DisplayWidth(before), Y: y, Shape: screen.CursorBar}
	}
}
