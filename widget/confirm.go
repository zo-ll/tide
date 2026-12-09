package widget

import (
	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
)

// Confirm is a yes/no question. The selection starts on No.
type Confirm struct {
	Question string
	Style    Style
	yes      bool
}

// Key handles a key. When done, yes tells whether the user said yes: y, or
// Enter on Yes. n, Escape and Ctrl-C say no; Tab and the arrows switch.
// y and n count only as typed text, so Ctrl+Y does not say yes.
func (c *Confirm) Key(k input.Key) (done, yes bool) {
	switch t := k.Text(); {
	case t == "y" || t == "Y":
		return true, true
	case t == "n" || t == "N" || k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == input.KeyEnter:
		return true, c.yes
	case k.Name == input.KeyTab || k.Name == input.KeyLeft || k.Name == input.KeyRight:
		c.yes = !c.yes
	}
	return false, false
}

// Draw draws the question in the middle of f.
func (c *Confirm) Draw(f *screen.Frame) {
	s := c.Style
	x, y, w, _ := modalBox(f, s, 80, 3, "Confirm")
	f.Text(x, y, fit(c.Question, w), s.TextSGR)
	yes, no := s.SelectedSGR, s.TextSGR
	if !c.yes {
		yes, no = no, yes
	}
	x = f.Text(x, y+2, " Yes ", yes)
	f.Text(x+2, y+2, " No ", no)
}
