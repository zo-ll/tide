package widget

import (
	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
)

// Prompt is a one-line text input in a box: a Field with a title and a label.
type Prompt struct {
	Title, Label string
	Style        Style
	field        Field
}

// NewPrompt returns a prompt with initial text and the cursor at its end.
func NewPrompt(title, label, initial string) *Prompt {
	return &Prompt{Title: title, Label: label, field: *NewField(initial)}
}

// Key handles a key. When done, ok tells whether the user confirmed; Text
// returns the text. Enter confirms, and Escape and Ctrl+C cancel. Field.Key
// lists the keys that edit the text.
func (p *Prompt) Key(k input.Key) (done, ok bool) {
	switch {
	case k.Name == input.KeyEnter:
		return true, true
	case k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	}
	p.field.Key(k)
	return false, false
}

// Paste inserts pasted text at the cursor, as Field.Paste does.
func (p *Prompt) Paste(s string) { p.field.Paste(s) }

// Text returns the text typed so far.
func (p *Prompt) Text() string { return p.field.Text() }

// Draw draws the prompt in the middle of f and places the cursor in it. A
// text wider than the field scrolls, so the cursor stays in view.
func (p *Prompt) Draw(f *screen.Frame) {
	s := p.Style
	x, y, w, _ := modalBox(f, s, 80, 3, p.Title)
	tx := f.Text(x, y, fit(p.Label, w), s.TextSGR)
	if c := p.field.Draw(f, tx, y, x+w-tx, s.FieldSGR); c.Visible {
		f.Cursor = c
	}
	f.Text(x, y+2, fit("Enter confirms, Esc cancels", w), s.TextSGR)
}
