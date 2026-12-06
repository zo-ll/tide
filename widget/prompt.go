package widget

import (
	"unicode"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
)

// Prompt is a one-line text input.
type Prompt struct {
	Title, Label string
	text         []rune
	cursor       int
}

// NewPrompt returns a prompt with initial text and the cursor at its end.
func NewPrompt(title, label, initial string) *Prompt {
	t := []rune(initial)
	return &Prompt{Title: title, Label: label, text: t, cursor: len(t)}
}

// Key handles a key. When done, ok tells whether the user confirmed; Text
// returns the text. As in readline, Ctrl+U deletes the text before the
// cursor and Ctrl+W deletes the word before the cursor.
func (p *Prompt) Key(k input.Key) (done, ok bool) {
	switch {
	case k.Name == input.KeyEnter:
		return true, true
	case k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == input.KeyLeft:
		p.cursor = max(p.cursor-1, 0)
	case k.Name == input.KeyRight:
		p.cursor = min(p.cursor+1, len(p.text))
	case k.Name == input.KeyHome || k.Mods&input.ModCtrl != 0 && k.Rune == 'a':
		p.cursor = 0
	case k.Name == input.KeyEnd || k.Mods&input.ModCtrl != 0 && k.Rune == 'e':
		p.cursor = len(p.text)
	case k.Mods == input.ModCtrl && k.Rune == 'u':
		p.text = p.text[p.cursor:]
		p.cursor = 0
	case k.Mods == input.ModCtrl && k.Rune == 'w':
		i := p.cursor
		for i > 0 && unicode.IsSpace(p.text[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(p.text[i-1]) {
			i--
		}
		p.text = append(p.text[:i], p.text[p.cursor:]...)
		p.cursor = i
	case k.Name == input.KeyBackspace:
		if p.cursor > 0 {
			p.text = append(p.text[:p.cursor-1], p.text[p.cursor:]...)
			p.cursor--
		}
	case k.Text() != "":
		r := []rune(k.Text())
		p.text = append(p.text[:p.cursor], append(r, p.text[p.cursor:]...)...)
		p.cursor += len(r)
	}
	return false, false
}

// Text returns the text typed so far.
func (p *Prompt) Text() string { return string(p.text) }

// Draw draws the prompt in the middle of f and places the cursor in it. A
// text wider than the field scrolls, so the cursor stays in view.
func (p *Prompt) Draw(f *screen.Frame) {
	x, y, w, _ := modalBox(f, 80, 3, p.Title)
	field := w - text.DisplayWidth(p.Label) - 1 // the cursor may sit after the text
	start := 0
	for start < p.cursor && text.DisplayWidth(string(p.text[start:p.cursor])) > field {
		start++
	}
	tx := f.Text(x, y, fit(p.Label, w), "")
	f.Text(tx, y, fit(string(p.text[start:]), max(field, 0)), "")
	f.Text(x, y+2, fit("Enter confirms, Esc cancels", w), "")
	if field > 0 {
		f.Cursor = screen.Cursor{Visible: true, X: tx + text.DisplayWidth(string(p.text[start:p.cursor])), Y: y, Shape: screen.CursorBar}
	}
}
