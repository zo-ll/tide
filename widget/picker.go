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
	Style Style
	// Match returns the items to show for the typed text, in the order to
	// show them. With Match nil, the picker shows the items that contain the
	// text, in any case, in their order.
	Match func(query string, items []string) []string
	query string
	idx   int
	// hidden: the last Draw had no room for an item, so Enter picks
	// nothing rather than an item the user cannot see.
	hidden bool
	// Where the last Draw put the box, with its border, and the items in it:
	// rows lines from line y, w columns from column x, the first of them item
	// start.
	box  struct{ x, y, w, h int }
	list struct{ x, y, w, rows, start int }
}

// Key handles a key. When done, ok tells whether the user picked an item;
// Choice returns it.
func (p *Picker) Key(k input.Key) (done, ok bool) {
	shown := p.shown()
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
		p.query, _ = cutLast(p.query)
	case k.Text() != "":
		p.query += k.Text()
	}
	p.shown() // the selection stays on an item that shows
	return false, false
}

// Mouse handles a mouse event at the cell of the frame that the last Draw
// drew. A click of the left button picks an item, and a click outside the box
// cancels. The wheel moves the selection. The results are as for Key.
func (p *Picker) Mouse(m input.Mouse) (done, ok bool) {
	shown := p.shown()
	switch {
	case m.Wheel != 0:
		p.idx += m.Wheel
		p.shown()
	case !m.Press || m.Motion || m.Button != 0 || m.WheelX != 0:
	case m.X < p.box.x || m.X >= p.box.x+p.box.w || m.Y < p.box.y || m.Y >= p.box.y+p.box.h:
		return true, false
	case m.X >= p.list.x && m.X < p.list.x+p.list.w && m.Y >= p.list.y && m.Y < p.list.y+p.list.rows:
		if i := p.list.start + m.Y - p.list.y; i < len(shown) {
			p.idx = i
			return true, true
		}
	}
	return false, false
}

// Choice returns the selected item, or "" if no item matches the filter.
func (p *Picker) Choice() string {
	if shown := p.shown(); p.idx < len(shown) {
		return shown[p.idx]
	}
	return ""
}

// shown returns the items to show, and keeps the selection on one of them.
// The program can change Items and Match at any time, also between two keys,
// so each use of the list clamps the selection again.
func (p *Picker) shown() []string {
	shown := p.filtered()
	p.idx = min(max(p.idx, 0), max(len(shown)-1, 0))
	return shown
}

func (p *Picker) filtered() []string {
	if p.Match != nil {
		return p.Match(p.query, p.Items)
	}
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
	shown := p.shown()
	s := p.Style
	x, y, w, h := modalBox(f, s, 92, max(len(shown), 1)+2, p.Title)
	p.box.x, p.box.y, p.box.w, p.box.h = x-2, y-1, w+4, h+2
	p.list.rows = 0
	f.Text(x, y, fit("search: "+p.query, w), s.TextSGR)
	gap := 2 // a blank row under the search field, when there is room
	if h < 3 {
		gap = 1
	}
	rows := h - gap
	// With no item to show, there is nothing to hide: Enter picks nothing
	// and ends.
	p.hidden = rows < 1 && len(shown) > 0
	if p.hidden {
		f.Text(x, y, fit("terminal too small", w), s.TextSGR)
	}
	if rows < 1 {
		return
	}
	start := max(0, p.idx-rows+1)
	p.list.x, p.list.y, p.list.w, p.list.rows, p.list.start = x, y+gap, w, rows, start
	for i := 0; i < rows && start+i < len(shown); i++ {
		marker, sgr := s.Marker, s.TextSGR
		if start+i == p.idx {
			marker, sgr = s.SelectedMarker, s.SelectedSGR
		}
		end := f.Text(x, y+gap+i, fit(marker+shown[start+i], w), sgr)
		for ; end < x+w && sgr != s.TextSGR; end++ { // the selected line is one bar
			f.Set(end, y+gap+i, screen.Cell{SGR: sgr})
		}
	}
}
