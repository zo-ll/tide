package widget

import (
	"strings"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
)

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
func (p *Picker) Key(k input.Key) (done, ok bool) {
	shown := p.filtered()
	switch {
	case k.Name == input.KeyEnter:
		if p.hidden {
			return false, false
		}
		return true, len(shown) > 0
	case k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case k.Name == input.KeyUp || k.Mods&input.ModCtrl != 0 && k.Rune == 'p':
		p.idx--
	case k.Name == input.KeyDown || k.Mods&input.ModCtrl != 0 && k.Rune == 'n':
		p.idx++
	case k.Name == input.KeyPageUp:
		p.idx -= 10
	case k.Name == input.KeyPageDown:
		p.idx += 10
	case k.Name == input.KeyBackspace:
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
func (p *Picker) Draw(f *screen.Frame) {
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
			f.Set(end, y+gap+i, screen.Cell{SGR: sgr})
		}
	}
}
