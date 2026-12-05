package tide

import (
	"strings"
	"unicode"
)

// The modal widgets do not block and do not read input. The host app keeps
// a widget while it is open, gives it each key from its own event loop with
// Key, and draws it over its own frame with Draw. Key reports done once the
// user confirmed or cancelled; the host then closes the widget.

// Picker is a searchable, scrollable list. Typed text filters the items.
type Picker struct {
	Title string
	Items []string
	query string
	idx   int
	// hidden: the last Draw had no room for an item, so Enter picks
	// nothing rather than an item the user cannot see.
	hidden bool
}

// Key handles a key. When done, ok tells whether the user picked an item;
// Choice returns it.
func (p *Picker) Key(k Key) (done, ok bool) {
	shown := p.filtered()
	switch {
	case k.Name == KeyEnter:
		if p.hidden {
			return false, false
		}
		return true, len(shown) > 0
	case k.Name == KeyEscape || k.Mods&ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == KeyUp || k.Mods&ModCtrl != 0 && k.Rune == 'p':
		p.idx--
	case k.Name == KeyDown || k.Mods&ModCtrl != 0 && k.Rune == 'n':
		p.idx++
	case k.Name == KeyPageUp:
		p.idx -= 10
	case k.Name == KeyPageDown:
		p.idx += 10
	case k.Name == KeyBackspace:
		if q := []rune(p.query); len(q) > 0 {
			p.query = string(q[:len(q)-1])
		}
	case k.Text() != "":
		p.query += k.Text()
	}
	p.idx = min(max(p.idx, 0), max(len(p.filtered())-1, 0))
	return false, false
}

// Choice returns the selected item, or "" if no item matches the filter.
func (p *Picker) Choice() string {
	if shown := p.filtered(); p.idx < len(shown) {
		return shown[p.idx]
	}
	return ""
}

func (p *Picker) filtered() []string {
	q := strings.ToLower(strings.TrimSpace(p.query))
	var out []string
	for _, item := range p.Items {
		if strings.Contains(strings.ToLower(item), q) {
			out = append(out, item)
		}
	}
	return out
}

// Draw draws the picker in the middle of f.
func (p *Picker) Draw(f *Frame) {
	shown := p.filtered()
	x, y, w, h := modalBox(f, 92, max(len(shown), 1)+2, p.Title)
	f.Text(x, y, fit("search: "+p.query, w), "")
	gap := 2 // a blank row under the search field, when there is room
	if h < 3 {
		gap = 1
	}
	rows := h - gap
	p.hidden = rows < 1
	if p.hidden {
		f.Text(x, y, fit("terminal too small", w), "")
		return
	}
	start := max(0, p.idx-rows+1)
	for i := 0; i < rows && start+i < len(shown); i++ {
		marker, sgr := "  ", ""
		if start+i == p.idx {
			marker, sgr = "> ", "\x1b[7m"
		}
		end := f.Text(x, y+gap+i, fit(marker+shown[start+i], w), sgr)
		for ; end < x+w && sgr != ""; end++ {
			f.Set(end, y+gap+i, Cell{SGR: sgr})
		}
	}
}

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
func (p *Prompt) Key(k Key) (done, ok bool) {
	switch {
	case k.Name == KeyEnter:
		return true, true
	case k.Name == KeyEscape || k.Mods&ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == KeyLeft:
		p.cursor = max(p.cursor-1, 0)
	case k.Name == KeyRight:
		p.cursor = min(p.cursor+1, len(p.text))
	case k.Name == KeyHome || k.Mods&ModCtrl != 0 && k.Rune == 'a':
		p.cursor = 0
	case k.Name == KeyEnd || k.Mods&ModCtrl != 0 && k.Rune == 'e':
		p.cursor = len(p.text)
	case k.Mods&ModCtrl != 0 && k.Rune == 'u':
		p.text = p.text[p.cursor:]
		p.cursor = 0
	case k.Mods&ModCtrl != 0 && k.Rune == 'w':
		i := p.cursor
		for i > 0 && unicode.IsSpace(p.text[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(p.text[i-1]) {
			i--
		}
		p.text = append(p.text[:i], p.text[p.cursor:]...)
		p.cursor = i
	case k.Name == KeyBackspace:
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
func (p *Prompt) Draw(f *Frame) {
	x, y, w, _ := modalBox(f, 80, 3, p.Title)
	field := w - DisplayWidth(p.Label) - 1 // the cursor may sit after the text
	start := 0
	for start < p.cursor && DisplayWidth(string(p.text[start:p.cursor])) > field {
		start++
	}
	tx := f.Text(x, y, fit(p.Label, w), "")
	f.Text(tx, y, fit(string(p.text[start:]), max(field, 0)), "")
	f.Text(x, y+2, fit("Enter confirms, Esc cancels", w), "")
	if field > 0 {
		f.Cursor = Cursor{Visible: true, X: tx + DisplayWidth(string(p.text[start:p.cursor])), Y: y, Shape: CursorBar}
	}
}

// Confirm is a yes/no question. The selection starts on No.
type Confirm struct {
	Question string
	yes      bool
}

// Key handles a key. When done, yes tells whether the user said yes: y, or
// Enter on Yes. n, Escape and Ctrl-C say no; Tab and the arrows switch.
// y and n count only as typed text, so Ctrl+Y does not say yes.
func (c *Confirm) Key(k Key) (done, yes bool) {
	switch t := k.Text(); {
	case t == "y" || t == "Y":
		return true, true
	case t == "n" || t == "N" || k.Name == KeyEscape || k.Mods&ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == KeyEnter:
		return true, c.yes
	case k.Name == KeyTab || k.Name == KeyLeft || k.Name == KeyRight:
		c.yes = !c.yes
	}
	return false, false
}

// Draw draws the question in the middle of f.
func (c *Confirm) Draw(f *Frame) {
	x, y, w, _ := modalBox(f, 80, 3, "Confirm")
	f.Text(x, y, fit(c.Question, w), "")
	yes, no := "\x1b[7m", ""
	if !c.yes {
		yes, no = no, yes
	}
	x = f.Text(x, y+2, " Yes ", yes)
	f.Text(x+2, y+2, " No ", no)
}

// modalBox clears a box with a border and a title in the middle of f, at
// most maxW columns wide with rows inner rows. It returns the inner area,
// which has one blank column on each side.
func modalBox(f *Frame, maxW, rows int, title string) (x, y, w, h int) {
	w = min(maxW, f.Cols-4)
	h = min(rows, f.Rows-4)
	x, y = (f.Cols-w)/2, (f.Rows-h)/2
	f.Fill(x-2, y-1, w+4, h+2, Cell{})
	f.Box(x-2, y-1, w+4, h+2, "")
	if title != "" {
		f.Text(x, y-1, " "+title+" ", "")
	}
	return x, y, w, h
}

// fit cuts s to at most w display columns.
func fit(s string, w int) string {
	r := []rune(s)
	for len(r) > 0 && DisplayWidth(string(r)) > w {
		r = r[:len(r)-1]
	}
	return string(r)
}
