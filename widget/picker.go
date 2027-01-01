package widget

import (
	"fmt"
	"slices"
	"strings"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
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
	// Ticked, if it is not nil, lets the user choose several items: Tab ticks or
	// unticks the selected item and goes to the next one, Shift+Tab to the one
	// before, and a click ticks or unticks an item. Enter then confirms, also
	// with nothing ticked, and Ticked holds the ticked items. The program can
	// tick items before. An item that the filter hides stays ticked, and so does
	// one that the program takes out of Items.
	Ticked map[string]bool
	// TickedMarker goes before each ticked item, after the Marker of Style, and
	// UntickedMarker before the others, such as "[x] " and "[ ] ".
	TickedMarker, UntickedMarker string
	// Other, without Ticked, lets the user answer with the typed text: after the
	// items comes a line for it, unless it is empty. Typed returns the text.
	Other bool
	query string
	idx   int  // the selected item
	typed bool // the user moved to the line for the typed text
	// last is the answer that was selected after the last Draw or key, and
	// room the space for the list in the last Draw. Only for Ticked and Other.
	last answer
	room struct {
		drawn bool
		w     int
		rows  bool // for at least one line
	}
	// hidden: the last Draw had no room for an item, so Enter picks
	// nothing rather than an item the user cannot see.
	hidden bool
	// Where the last Draw put the box, with its border, and the items in it:
	// rows lines from line y, w columns from column x, the first of them item
	// start.
	box  struct{ x, y, w, h int }
	list struct {
		x, y, w, rows, start int
		drawn                []string // the items in the rows
		typed                bool     // after them came the line for the typed text, query
		query                string
	}
}

// answer is the selected line of a Picker: an item, the typed text, or nothing.
type answer struct {
	known, item, typed bool
	text               string // of the item
}

// more reports whether the picker takes other answers than one item.
func (p *Picker) more() bool { return p.Ticked != nil || p.Other }

// note keeps the selected answer for follow.
func (p *Picker) note(shown []string) {
	p.last = answer{known: true}
	if at := p.selected(shown); at < len(shown) {
		p.last.item, p.last.text = true, shown[at]
	} else {
		p.last.typed = p.lines(shown) > len(shown)
	}
}

// follow selects the last answer again if the program changed the items since.
// It reports false if that answer is gone: the user does not know yet what is
// selected now.
func (p *Picker) follow(shown []string) bool {
	switch {
	case !p.more() || !p.last.known:
	case p.last.typed:
		p.typed = p.typed || len(shown) > 0
		return p.lines(shown) > len(shown)
	case !p.last.item:
		return p.lines(shown) == 0
	case p.selected(shown) >= len(shown) || shown[p.idx] != p.last.text:
		i := slices.Index(shown, p.last.text)
		if i < 0 {
			return false
		}
		p.idx, p.typed = i, false
	}
	return true
}

// unseen reports whether the terminal is too small to show the answer.
func (p *Picker) unseen(shown []string) bool {
	if !p.more() {
		return p.hidden
	}
	at, lines := p.selected(shown), p.lines(shown)
	if !p.room.drawn || lines == 0 && p.ticks() == 0 {
		return false
	}
	need := text.DisplayWidth(p.Style.SelectedMarker)
	if p.Ticked != nil {
		need += max(text.DisplayWidth(p.TickedMarker), text.DisplayWidth(p.UntickedMarker))
	}
	first := 1
	switch {
	case at < len(shown):
		_, first = text.Grapheme(shown[at])
	case lines > len(shown):
		need += len(useText)
		_, first = text.Grapheme(p.query)
	}
	return !p.room.rows || p.room.w < need+max(first, 1)
}

// useText comes before the typed text on its line.
const useText = `Use "`

// ticks returns how many items are ticked.
func (p *Picker) ticks() (n int) {
	for _, is := range p.Ticked {
		if is {
			n++
		}
	}
	return n
}

// Paste adds pasted text, such as Event.Paste, to the typed text. Line breaks
// and control characters are as for Field.Paste.
func (p *Picker) Paste(s string) {
	p.follow(p.shown())
	fd := NewField(p.query)
	fd.Paste(s)
	if p.query != fd.Text() {
		p.query = fd.Text()
		p.note(p.shown())
	}
}

// Key handles a key. When done, ok tells whether the user picked an item, and
// Choice returns it, or confirmed in the way that Ticked and Other tell.
func (p *Picker) Key(k input.Key) (done, ok bool) {
	shown := p.shown()
	known := p.follow(shown)
	query := p.query
	switch {
	case k.Name == input.KeyEnter:
		if p.unseen(shown) || !known && p.Ticked == nil {
			return false, false
		}
		return true, p.Ticked != nil || p.lines(shown) > 0
	case k.Name == input.KeyEscape || k.Mods&input.ModCtrl != 0 && k.Rune == 'c':
		return true, false
	case p.Ticked != nil && k.Name == input.KeyTab:
		if !known {
			return false, false
		}
		p.tick(shown)
		if k.Mods&input.ModShift != 0 {
			p.move(shown, -1)
		} else {
			p.move(shown, 1)
		}
	case k.Name == input.KeyUp || k.Mods&input.ModCtrl != 0 && k.Rune == 'p':
		p.move(shown, -1)
	case k.Name == input.KeyDown || k.Mods&input.ModCtrl != 0 && k.Rune == 'n':
		p.move(shown, 1)
	case k.Name == input.KeyPageUp:
		p.move(shown, -10)
	case k.Name == input.KeyPageDown:
		p.move(shown, 10)
	case k.Name == input.KeyBackspace:
		p.query, _ = cutLast(p.query)
	case k.Text() != "":
		p.query += k.Text()
	}
	shown = p.shown()              // the selection stays on a line that shows
	if known || p.query != query { // else the next Draw shows what is selected now
		p.note(shown)
	}
	return false, false
}

// Mouse handles a mouse event at the cell of the frame that the last Draw
// drew. A click of the left button picks an item, or ticks it if the user can
// choose several, and a click outside the box cancels. The wheel moves the
// selection. The results are as for Key.
func (p *Picker) Mouse(m input.Mouse) (done, ok bool) {
	shown := p.shown()
	known := p.follow(shown)
	switch {
	case m.Wheel != 0:
		p.move(shown, m.Wheel)
		if known {
			p.note(shown)
		}
	case !m.Press || m.Motion || m.Button != 0 || m.WheelX != 0:
	case m.X < p.box.x || m.X >= p.box.x+p.box.w || m.Y < p.box.y || m.Y >= p.box.y+p.box.h:
		return true, false
	case m.X >= p.list.x && m.X < p.list.x+p.list.w && m.Y >= p.list.y && m.Y < p.list.y+p.list.rows:
		if !p.selectRow(shown, m.Y-p.list.y) {
			break
		}
		p.note(shown)
		if p.more() && p.unseen(shown) {
			break
		}
		if p.Ticked != nil {
			p.tick(shown)
			break
		}
		return true, true
	}
	return false, false
}

// selectRow selects what the last Draw put in a row, and reports whether the
// list still has it: the program can have changed the items since.
func (p *Picker) selectRow(shown []string, row int) bool {
	if row >= len(p.list.drawn) {
		if row > len(p.list.drawn) || !p.list.typed || p.query != p.list.query || p.lines(shown) == len(shown) {
			return false
		}
		p.typed = true
		return true
	}
	item, i := p.list.drawn[row], p.list.start+row
	if i >= len(shown) || shown[i] != item {
		if i = slices.Index(shown, item); i < 0 {
			return false
		}
	}
	p.idx, p.typed = i, false
	return true
}

// selected returns the line that is selected: the index of an item, or
// len(shown) for the typed text. That line is also selected if no item shows.
func (p *Picker) selected(shown []string) int {
	if p.lines(shown) > len(shown) && (p.typed || len(shown) == 0) {
		return len(shown)
	}
	return p.idx
}

// move moves the selection by n lines, unless the answer that the user sees is
// gone.
func (p *Picker) move(shown []string, n int) {
	if !p.follow(shown) {
		return
	}
	to := min(max(p.selected(shown)+n, 0), max(p.lines(shown)-1, 0))
	if to < len(shown) {
		p.idx, p.typed = to, false
	} else if len(shown) > 0 {
		p.typed = true
	}
}

// tick ticks the selected item, or unticks it.
func (p *Picker) tick(shown []string) {
	if len(shown) == 0 || p.unseen(shown) {
		return
	}
	if item := shown[p.idx]; p.Ticked[item] {
		delete(p.Ticked, item)
	} else {
		p.Ticked[item] = true
	}
}

// Typed returns the typed text if its line is the selected one (see Other).
func (p *Picker) Typed() (typed string, ok bool) {
	shown := p.shown()
	p.follow(shown)
	if p.lines(shown) == len(shown) || p.selected(shown) < len(shown) {
		return "", false
	}
	return p.query, true
}

// lines returns how many lines the list has: the shown items, and the line for
// the typed text.
func (p *Picker) lines(shown []string) int {
	if p.Other && p.Ticked == nil && p.query != "" {
		return len(shown) + 1
	}
	return len(shown)
}

// Choice returns the selected item, or "" if no item matches the filter or the
// line for the typed text is selected.
func (p *Picker) Choice() string {
	shown := p.shown()
	p.follow(shown)
	if p.selected(shown) < len(shown) {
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
	p.typed = p.typed && p.lines(shown) > len(shown)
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
	p.follow(shown)
	p.note(shown)
	s := p.Style
	x, y, w, h := modalBox(f, s, 92, max(p.lines(shown), 1)+2, p.Title)
	p.box.x, p.box.y, p.box.w, p.box.h = x-2, y-1, w+4, h+2
	p.list.rows, p.list.drawn, p.list.typed, p.list.query = 0, p.list.drawn[:0], false, p.query
	label, query := "search: ", p.query
	if p.Other { // the end is what the user edits
		for over := text.DisplayWidth(label+query) - w; over > 0 && query != ""; {
			ch, cw := text.Grapheme(query)
			query = query[len(ch):]
			over -= cw
		}
	}
	f.Text(x, y, fit(label+query, w), s.TextSGR)
	gap := 2 // a blank row under the search field, when there is room
	if h < 3 {
		gap = 1
	}
	rows := h - gap
	// With no item to show, there is nothing to hide: Enter picks nothing
	// and ends.
	p.hidden = rows < 1 && p.lines(shown) > 0
	p.room.drawn, p.room.w, p.room.rows = true, w, f.Rows-4 >= 2 // as modalBox
	p.hidden = p.hidden || p.more() && p.unseen(shown)
	if p.hidden {
		f.Text(x, y, fit("terminal too small", w), s.TextSGR)
	}
	if rows < 1 || p.hidden {
		return
	}
	if gap == 2 && p.Ticked != nil {
		f.Text(x, y+1, fit(fmt.Sprintf("%d chosen. Tab chooses, Enter confirms", p.ticks()), w), s.TextSGR)
	}
	at := p.selected(shown)
	start := max(0, at-rows+1)
	p.list.x, p.list.y, p.list.w, p.list.rows, p.list.start = x, y+gap, w, rows, start
	for i := 0; i < rows && start+i < p.lines(shown); i++ {
		marker, sgr := s.Marker, s.TextSGR
		if start+i == at {
			marker, sgr = s.SelectedMarker, s.SelectedSGR
		}
		line := marker
		if start+i < len(shown) {
			p.list.drawn = append(p.list.drawn, shown[start+i])
		} else {
			p.list.typed = true
		}
		switch {
		case start+i == len(shown):
			line += useText + p.query + `"`
		case p.Ticked[shown[start+i]]:
			line += p.TickedMarker + shown[start+i]
		case p.Ticked != nil:
			line += p.UntickedMarker + shown[start+i]
		default:
			line += shown[start+i]
		}
		end := f.Text(x, y+gap+i, fit(line, w), sgr)
		for ; end < x+w && sgr != s.TextSGR; end++ { // the selected line is one bar
			f.Set(end, y+gap+i, screen.Cell{SGR: sgr})
		}
	}
}
