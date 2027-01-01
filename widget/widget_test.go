package widget

import (
	"cmp"
	"strings"
	"testing"
	"time"

	"github.com/zo-ll/tide/input"
	"github.com/zo-ll/tide/screen"
)

// keys turns a script into keys: runes are typed, the names in braces,
// such as {down}, are named keys, and {^u} is Ctrl+U.
func keys(script string) []input.Key {
	var out []input.Key
	for script != "" {
		if script[0] == '{' {
			end := strings.IndexByte(script, '}')
			if name := script[1:end]; name[0] == '^' {
				out = append(out, input.Key{Rune: rune(name[1]), Mods: input.ModCtrl})
			} else {
				out = append(out, input.Key{Name: name})
			}
			script = script[end+1:]
			continue
		}
		r := []rune(script)[0]
		out = append(out, input.Key{Rune: r})
		script = script[len(string(r)):]
	}
	return out
}

// run feeds keys to a widget until it is done, and fails if it never is.
func run(t *testing.T, key func(input.Key) (bool, bool), script string) bool {
	t.Helper()
	for _, k := range keys(script) {
		if done, ok := key(k); done {
			return ok
		}
	}
	t.Fatalf("still open after %q", script)
	return false
}

func TestPicker(t *testing.T) {
	items := []string{"alpha", "beta", "gamma"}
	for _, c := range []struct{ script, want string }{
		{"{enter}", "alpha"},
		{"{down}{down}{enter}", "gamma"},
		{"{down}{down}{down}{up}{enter}", "beta"},
		{"gam{enter}", "gamma"},
		{"x{backspace}{down}{enter}", "beta"},
		{"{escape}", ""},
		{"zzz{enter}", ""},
	} {
		p := &Picker{Items: items}
		if ok := run(t, p.Key, c.script); ok != (c.want != "") || ok && p.Choice() != c.want {
			t.Errorf("%q: ok=%v choice=%q, want %q", c.script, ok, p.Choice(), c.want)
		}
	}
}

func TestPrompt(t *testing.T) {
	for _, c := range []struct {
		initial, script, want string
		ok                    bool
	}{
		{"", "hi{enter}", "hi", true},
		{"old", "{enter}", "old", true},
		{"abc", "{left}{backspace}{enter}", "ac", true},
		{"bc", "{home}a{end}d{enter}", "abcd", true},
		{"x", "y{escape}", "", false},
		{"old", "{^u}new{enter}", "new", true},
		{"abcd", "{left}{left}{^u}{enter}", "cd", true},
		{"one two  ", "{^w}{enter}", "one ", true},
		{"one two", "{left}{left}{^w}{enter}", "one wo", true},
		{"one", "{home}{^w}{^u}{enter}", "one", true},
	} {
		p := NewPrompt("t", "> ", c.initial)
		ok := run(t, p.Key, c.script)
		if ok != c.ok || ok && p.Text() != c.want {
			t.Errorf("%q+%q: ok=%v text=%q", c.initial, c.script, ok, p.Text())
		}
	}
}

func TestWidgetsEditWholeCharacters(t *testing.T) {
	const family = "👨\u200d👩\u200d👧"
	for script, want := range map[string]string{
		"{backspace}{enter}":             "a",
		"{left}x{enter}":                 "ax" + family,
		"{left}{left}{right}x{enter}":    "ax" + family,
		"{home}{right}{right}x{enter}":   "a" + family + "x",
		"{left}{backspace}{end}y{enter}": family + "y",
	} {
		p := NewPrompt("t", "", "a"+family)
		if run(t, p.Key, script); p.Text() != want {
			t.Errorf("%s: %+q, want %+q", script, p.Text(), want)
		}
	}
	p := &Picker{Items: []string{"a", "b"}}
	if run(t, p.Key, family+"{backspace}b{enter}"); p.Choice() != "b" {
		t.Errorf("choice %q", p.Choice())
	}
}

func TestPromptIgnoresCtrlAltEdits(t *testing.T) {
	p := NewPrompt("t", "", "ab cd")
	for _, r := range "uw" {
		p.Key(input.Key{Rune: r, Mods: input.ModCtrl | input.ModAlt})
	}
	if p.Text() != "ab cd" {
		t.Fatalf("text %q", p.Text())
	}
}

func TestConfirm(t *testing.T) {
	for script, want := range map[string]bool{
		"{enter}": false, "{tab}{enter}": true, "{right}{enter}": true,
		"y": true, "n": false, "{tab}{escape}": false, "x{tab}{enter}": true,
	} {
		c := &Confirm{Question: "close?"}
		if got := run(t, c.Key, script); got != want {
			t.Errorf("%q: got %v, want %v", script, got, want)
		}
	}
}

// look is a style for the tests: tide has none of its own.
var look = Style{
	Border: screen.BoxGlyphs{Horizontal: "─", Vertical: "│", TopLeft: "┌", TopRight: "┐", BottomLeft: "└", BottomRight: "┘"},
	Marker: "  ", SelectedMarker: "> ", SelectedSGR: "\x1b[7m",
}

func TestWidgetsDrawInTheMiddle(t *testing.T) {
	f := screen.NewFrame(40, 12)
	p := NewPrompt("Rename", "name: ", "ab")
	p.Style = look
	p.Draw(f)
	row := ""
	for x := 0; x < f.Cols; x++ {
		row += f.At(x, f.Cursor.Y).Ch
	}
	if !strings.Contains(row, "│name: ab") || !f.Cursor.Visible || f.At(f.Cursor.X-1, f.Cursor.Y).Ch != "b" {
		t.Fatalf("row %q, cursor %+v", row, f.Cursor)
	}
	// A frame smaller than the box must not panic.
	(&Picker{Title: "t", Items: []string{"a"}}).Draw(screen.NewFrame(3, 2))
	(&Confirm{Question: "q"}).Draw(screen.NewFrame(0, 0))
}

func TestConfirmIgnoresCtrlY(t *testing.T) {
	c := &Confirm{Question: "destroy?"}
	if done, _ := c.Key(input.Key{Rune: 'y', Mods: input.ModCtrl}); done {
		t.Fatal("Ctrl+Y answered the question")
	}
	if done, yes := c.Key(input.Key{Name: input.KeyEnter}); !done || yes {
		t.Fatal("the selection left No")
	}
}

// A text wider than the field scrolls inside the box, with the cursor in
// view, and no widget writes over its right border.
func TestWidgetTextStaysInsideTheBox(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	for _, w := range []interface{ Draw(*screen.Frame) }{
		&Prompt{Title: "Rename", Label: "name: ", Style: look, field: *NewField(long)},
		&Picker{Title: "t", Items: []string{long}, Style: look},
		&Confirm{Question: long, Style: look},
	} {
		f := screen.NewFrame(30, 12)
		w.Draw(f)
		for y := 0; y < f.Rows; y++ {
			// The box is 30 wide: 28 is its blank margin, 29 its border.
			if c := f.At(28, y).Ch; c != "" && c != "─" {
				t.Fatalf("%T: %q in the margin, row %d", w, c, y)
			}
		}
		if p, ok := w.(*Prompt); ok {
			if !f.Cursor.Visible || f.Cursor.X > 28 || f.At(f.Cursor.X-1, f.Cursor.Y).Ch != "j" {
				t.Fatalf("cursor %+v not after the last typed rune", f.Cursor)
			}
			p.Key(input.Key{Name: input.KeyBackspace})
			p.Draw(f)
			if f.At(f.Cursor.X-1, f.Cursor.Y).Ch != "i" {
				t.Fatal("the edit is not in view")
			}
		}
	}
}

// In a short terminal the picker shows what it can, and Enter never picks
// an item that is not on the screen.
func TestPickerInAShortTerminal(t *testing.T) {
	p := &Picker{Items: []string{"one", "two"}}
	p.Draw(screen.NewFrame(40, 6)) // two inner rows: the search field and one item
	p.Key(input.Key{Name: input.KeyDown})
	p.Draw(screen.NewFrame(40, 6))
	if done, ok := p.Key(input.Key{Name: input.KeyEnter}); !done || !ok || p.Choice() != "two" {
		t.Fatal("the shown item was not picked")
	}
	q := &Picker{Items: []string{"one"}}
	q.Draw(screen.NewFrame(40, 5)) // one inner row: no room for an item
	if done, _ := q.Key(input.Key{Name: input.KeyEnter}); done {
		t.Fatal("Enter picked an item that was not shown")
	}
}

// tide has no look of its own: with an empty style, a widget draws only its
// text, with no glyph and no SGR. With a style, it draws each part in it.
func TestWidgetsTakeTheirStyleFromTheProgram(t *testing.T) {
	draw := func(s Style) []*screen.Frame {
		p := NewPrompt("Rename", "name: ", "ab")
		p.Style = s
		var frames []*screen.Frame
		for _, w := range []interface{ Draw(*screen.Frame) }{
			&Picker{Title: "Open", Items: []string{"one", "two"}, Style: s},
			p,
			&Confirm{Question: "close?", Style: s},
		} {
			f := screen.NewFrame(40, 12)
			w.Draw(f)
			frames = append(frames, f)
		}
		return frames
	}
	for _, f := range draw(Style{}) {
		for y := 0; y < f.Rows; y++ {
			for x := 0; x < f.Cols; x++ {
				if c := f.At(x, y); c.SGR != "" || strings.ContainsAny(c.Ch, "─│┌┐└┘>") {
					t.Fatalf("empty style: cell %d,%d is %+v", x, y, *c)
				}
			}
		}
	}
	s := Style{
		Border:    screen.BoxGlyphs{Horizontal: "=", Vertical: "!", TopLeft: "1", TopRight: "2", BottomLeft: "3", BottomRight: "4"},
		BorderSGR: "B", TitleSGR: "T", TextSGR: "X", FieldSGR: "F",
		Marker: "- ", SelectedMarker: "* ", SelectedSGR: "S",
	}
	text := func(f *screen.Frame, y int) (row string, sgrs []string) {
		for x := 0; x < f.Cols; x++ {
			c := f.At(x, y)
			row += cmp.Or(c.Ch, " ") // one column for each cell
			sgrs = append(sgrs, c.SGR)
		}
		return row, sgrs
	}
	find := func(f *screen.Frame, sub string) (x, y int) {
		for y := 0; y < f.Rows; y++ {
			if row, _ := text(f, y); strings.Contains(row, sub) {
				return len([]rune(row[:strings.Index(row, sub)])), y
			}
		}
		t.Fatalf("no %q on the screen", sub)
		return
	}
	frames := draw(s)
	picker, prompt, confirm := frames[0], frames[1], frames[2]
	for _, c := range []struct {
		f    *screen.Frame
		sub  string
		want string
	}{
		{picker, "1=", "B"}, {picker, "Open", "T"}, {picker, "search:", "X"},
		{picker, "* one", "S"}, {picker, "- two", "X"},
		{prompt, "name:", "X"}, {prompt, "ab", "F"},
		{confirm, "close?", "X"}, {confirm, "No", "S"}, {confirm, "Yes", "X"},
	} {
		x, y := find(c.f, c.sub)
		if got := c.f.At(x, y).SGR; got != c.want {
			t.Errorf("%q has the SGR %q, want %q", c.sub, got, c.want)
		}
	}
}

// The program decides which items a picker shows, and in which order. Keys,
// Choice and Enter work on what Match returns.
func TestPickerMatch(t *testing.T) {
	p := &Picker{Items: []string{"alpha", "beta", "gamma"}}
	p.Match = func(q string, items []string) []string {
		if q == "" {
			return nil // nothing until the user types
		}
		var out []string
		for i := len(items) - 1; i >= 0; i-- { // reversed, and only those with an a
			if strings.Contains(items[i], q) {
				out = append(out, items[i])
			}
		}
		return out
	}
	if done, ok := p.Key(input.Key{Name: input.KeyEnter}); !done || ok {
		t.Fatal("Enter with no item picked one")
	}
	p = &Picker{Items: p.Items, Match: p.Match}
	for _, k := range keys("a{down}") {
		p.Key(k)
	}
	if got := p.Choice(); got != "beta" {
		t.Fatalf("Choice %q, want beta: the second of gamma, beta, alpha", got)
	}
	f := screen.NewFrame(40, 12)
	p.Draw(f)
	var rows []string
	for y := 0; y < f.Rows; y++ {
		row := ""
		for x := 0; x < f.Cols; x++ {
			row += cmp.Or(f.At(x, y).Ch, " ")
		}
		rows = append(rows, row)
	}
	screenText := strings.Join(rows, "\n")
	if strings.Index(screenText, "gamma") > strings.Index(screenText, "alpha") || !strings.Contains(screenText, "beta") {
		t.Fatalf("the items are not in the order of Match:\n%s", screenText)
	}
	p.Match = nil // the program can change it while the picker is open
	p.Key(input.Key{Name: input.KeyUp})
	if got := p.Choice(); got != "alpha" {
		t.Fatalf("without Match: Choice %q, want alpha, the first that contains a", got)
	}
}

// When the program changes Items or Match between two keys, the selection
// moves onto an item that shows: the next draw shows the items, and Enter
// picks one that exists, or nothing.
func TestPickerChangedWithoutAKey(t *testing.T) {
	for _, change := range []func(p *Picker){
		func(p *Picker) { p.Items = []string{"b1", "b2"} },
		func(p *Picker) { p.Match = func(_ string, items []string) []string { return items[:1] } },
		func(p *Picker) { p.Match = func(string, []string) []string { return nil } },
	} {
		p := &Picker{Items: []string{"a1", "a2", "a3", "a4", "a5"}}
		for range 4 {
			p.Key(input.Key{Name: input.KeyDown})
		}
		change(p)
		f := screen.NewFrame(40, 12)
		p.Draw(f)
		drawn := ""
		for y := 0; y < f.Rows; y++ {
			for x := 0; x < f.Cols; x++ {
				drawn += f.At(x, y).Ch
			}
		}
		want := p.Choice()
		if want != "" && !strings.Contains(drawn, want) {
			t.Errorf("the selected item %q is not drawn: %q", want, drawn)
		}
		done, ok := p.Key(input.Key{Name: input.KeyEnter})
		if !done || ok != (want != "") || ok && p.Choice() == "" {
			t.Errorf("Enter: done %v ok %v choice %q", done, ok, p.Choice())
		}
	}
}

// An empty result in a short terminal has no item to hide: Enter ends the
// picker and picks nothing.
func TestPickerEmptyInAShortTerminal(t *testing.T) {
	p := &Picker{Items: []string{"a"}, Match: func(string, []string) []string { return nil }}
	p.Draw(screen.NewFrame(40, 5))
	if done, ok := p.Key(input.Key{Name: input.KeyEnter}); !done || ok {
		t.Fatalf("Enter: done %v ok %v, want done and no pick", done, ok)
	}
}

func TestPickerMouse(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e", "f"}
	open := func() *Picker { // 4 rows: the search, a blank one, and 2 items
		p := &Picker{Items: items}
		p.Draw(screen.NewFrame(20, 8))
		return p
	}
	click := func(x, y int) input.Mouse { return input.Mouse{X: x, Y: y, Press: true} }
	for _, c := range []struct {
		name     string
		m        input.Mouse
		done, ok bool
		choice   string
	}{
		{"first item", click(4, 4), true, true, "a"},
		{"second item", click(15, 5), true, true, "b"},
		{"search line", click(4, 2), false, false, "a"},
		{"bottom border", click(4, 6), false, false, "a"},
		{"left border", click(0, 5), false, false, "a"},
		{"left margin", click(1, 5), false, false, "a"},
		{"first column", click(2, 5), true, true, "b"},
		{"last column", click(17, 5), true, true, "b"},
		{"right margin", click(18, 5), false, false, "a"},
		{"right border", click(19, 5), false, false, "a"},
		{"above", click(4, 0), true, false, "a"},
		{"left", click(-1, 4), true, false, "a"},
		{"release", input.Mouse{X: 4, Y: 5}, false, false, "a"},
		{"right button", input.Mouse{X: 4, Y: 5, Press: true, Button: 2}, false, false, "a"},
		{"wheel", input.Mouse{X: 4, Y: 5, Press: true, Wheel: 1}, false, false, "b"},
		{"wheel up at the top", input.Mouse{Press: true, Wheel: -1}, false, false, "a"},
	} {
		p := open()
		if done, ok := p.Mouse(c.m); done != c.done || ok != c.ok || p.Choice() != c.choice {
			t.Errorf("%s: %v %v %q", c.name, done, ok, p.Choice())
		}
	}

	// After a scroll, a click picks what the line shows.
	p := open()
	for range 3 {
		p.Mouse(input.Mouse{Press: true, Wheel: 1})
	}
	p.Draw(screen.NewFrame(20, 8))
	if done, ok := p.Mouse(click(4, 4)); !done || !ok || p.Choice() != "c" {
		t.Errorf("after a scroll: %v %v %q", done, ok, p.Choice())
	}
	// A line without an item picks nothing.
	p = &Picker{}
	p.Draw(screen.NewFrame(20, 8))
	if done, _ := p.Mouse(click(4, 4)); done {
		t.Error("a click without an item picked one")
	}
}

// With Ticked, the user chooses several items, also over several filters.
func TestPickerTicked(t *testing.T) {
	shiftTab := input.Key{Name: input.KeyTab, Mods: input.ModShift}
	for _, c := range []struct {
		script, want string
		ok           bool
	}{
		{"{enter}", "beta", true}, // ticked at the start
		{"{tab}{enter}", "alpha beta", true},
		{"{tab}{tab}{enter}", "alpha", true}, // Tab goes to the next item, and unticks it
		{"gam{tab}{backspace}{backspace}{backspace}{enter}", "beta gamma", true},
		{"gam{tab}{tab}{enter}", "beta", true}, // the only match, twice
		{"zzz{tab}{enter}", "beta", true},
		{"{tab}{escape}", "alpha beta", false},
	} {
		p := &Picker{Items: []string{"alpha", "beta", "gamma"}, Ticked: map[string]bool{"beta": true}}
		if ok := run(t, p.Key, c.script); ok != c.ok || ticked(p) != c.want {
			t.Errorf("%q: ok=%v ticked %q, want %v %q", c.script, ok, ticked(p), c.ok, c.want)
		}
	}
	p := &Picker{Items: []string{"alpha", "beta", "gamma"}, Ticked: map[string]bool{}}
	run := func(k input.Key) { p.Key(k) }
	run(input.Key{Name: input.KeyDown})
	run(shiftTab)
	if ticked(p) != "beta" || p.Choice() != "alpha" {
		t.Errorf("Shift+Tab: ticked %q, selected %q", ticked(p), p.Choice())
	}
}

func ticked(p *Picker) string {
	var out []string
	for _, item := range p.Items {
		if p.Ticked[item] {
			out = append(out, item)
		}
	}
	return strings.Join(out, " ")
}

func TestPickerTickedMouseAndDraw(t *testing.T) {
	p := &Picker{Items: []string{"alpha", "beta"}, Ticked: map[string]bool{}, TickedMarker: "[x] ", UntickedMarker: "[ ] "}
	f := screen.NewFrame(60, 12)
	p.Draw(f)
	click := input.Mouse{X: p.list.x, Y: p.list.y + 1, Press: true}
	if done, _ := p.Mouse(click); done || ticked(p) != "beta" {
		t.Fatalf("click: done %v, ticked %q", done, ticked(p))
	}
	f = screen.NewFrame(60, 12)
	p.Draw(f)
	all := frameText(f)
	for _, want := range []string{"[ ] alpha", "[x] beta", "1 chosen"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	// With no room for an item, Enter and Tab do nothing that the user cannot see.
	p.Draw(screen.NewFrame(60, 5))
	p.Key(input.Key{Name: input.KeyTab})
	if done, _ := p.Key(input.Key{Name: input.KeyEnter}); done || ticked(p) != "beta" {
		t.Errorf("short terminal: done %v, ticked %q", done, ticked(p))
	}
}

// With Other, the line after the items offers the typed text.
func TestPickerOther(t *testing.T) {
	for _, c := range []struct {
		script, choice, typed string
		ok                    bool
	}{
		{"{enter}", "alpha", "", true},
		{"{down}{down}{down}{enter}", "beta", "", true}, // nothing typed: no line for it
		{"al{enter}", "alpha", "", true},
		{"al{down}{enter}", "", "al", true},
		{"al{down}{up}{enter}", "alpha", "", true},
		{" new {enter}", "", " new ", true},
		{"al{down}{backspace}{enter}", "", "a", true},                // more items match, and the line stays selected
		{"al{down}{backspace}{backspace}{enter}", "alpha", "", true}, // no text: back to the item
		{"zz{backspace}{backspace}al{enter}", "alpha", "", true},
		{"{down}b{enter}", "beta", "", true}, // the only match stays selected
		{"zz{down}{backspace}{backspace}al{enter}", "alpha", "", true},
		{"new{escape}", "", "new", false},
	} {
		p := &Picker{Items: []string{"alpha", "beta"}, Other: true}
		ok := run(t, p.Key, c.script)
		typed, is := p.Typed()
		if ok != c.ok || p.Choice() != c.choice || typed != c.typed || is != (c.typed != "") {
			t.Errorf("%q: ok=%v choice %q typed %q %v, want %v %q %q", c.script, ok, p.Choice(), typed, is, c.ok, c.choice, c.typed)
		}
	}
	p := &Picker{Items: []string{"alpha", "beta"}, Other: true}
	p.Key(input.Key{Rune: 'a'})
	f := screen.NewFrame(60, 12)
	p.Draw(f)
	if all := frameText(f); !strings.Contains(all, `Use "a"`) {
		t.Errorf("no line for the text in\n%s", all)
	}
	if done, ok := p.Mouse(input.Mouse{X: p.list.x, Y: p.list.y + 2, Press: true}); !done || !ok {
		t.Errorf("click on the line: %v %v", done, ok)
	}
	if text, ok := p.Typed(); text != "a" || !ok {
		t.Errorf("click on the line gives %q %v", text, ok)
	}
}

func frameText(f *screen.Frame) string {
	var b strings.Builder
	for y := range f.Rows {
		for x := range f.Cols {
			b.WriteString(cmp.Or(f.At(x, y).Ch, " "))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// The program changes the items while the picker is open: the line for the typed
// text stays selected, and a click is about what the user saw.
func TestPickerChangedItems(t *testing.T) {
	typedA := func() *Picker {
		p := &Picker{Items: []string{"alpha", "beta"}, Other: true}
		p.Key(input.Key{Rune: 'a'})
		p.Draw(screen.NewFrame(60, 12))
		return p
	}
	click := func(p *Picker, row int) (bool, bool) {
		return p.Mouse(input.Mouse{X: p.list.x, Y: p.list.y + row, Press: true})
	}
	p := typedA()
	p.Key(input.Key{Name: input.KeyPageDown})
	p.Items = []string{"alpha", "beta", "gamma"}
	if text, ok := p.Typed(); text != "a" || !ok {
		t.Errorf("more items: %q %v, item %q", text, ok, p.Choice())
	}
	p = typedA()
	p.Items = []string{"alpha"}
	if done, _ := click(p, 1); done {
		t.Error("a click on an item that is gone ends the picker")
	}
	p.Items = []string{"new a", "alpha", "beta"}
	if done, ok := click(p, 1); !done || !ok || p.Choice() != "beta" {
		t.Errorf("a click on an item that moved: %v %v %q", done, ok, p.Choice())
	}
	if done, ok := click(p, 2); !done || !ok || p.Choice() != "" {
		t.Errorf("a click on the line for the text that moved: %v %v %q", done, ok, p.Choice())
	}
	p = typedA()
	p.Key(input.Key{Rune: 'l'})
	if done, _ := click(p, 2); done {
		t.Error("a click on a text that changed ends the picker")
	}

	p = &Picker{Items: []string{"alpha", "beta"}, Ticked: map[string]bool{"alpha": true, "beta": false}}
	p.Draw(screen.NewFrame(60, 12))
	p.Items = []string{"alpha", "gamma"}
	click(p, 1)
	if len(p.Ticked) != 2 || p.Ticked["gamma"] {
		t.Errorf("a click on an item that is gone: ticked %v", p.Ticked)
	}
	p.Items = []string{"gamma"}
	f := screen.NewFrame(60, 12)
	p.Draw(f)
	if all := frameText(f); !strings.Contains(all, "1 chosen") {
		t.Errorf("the count is not that of Ticked %v in\n%s", p.Ticked, all)
	}
}

// Nothing is ticked or confirmed that the user cannot see.
func TestPickerTickedWithoutRoom(t *testing.T) {
	tab, enter := input.Key{Name: input.KeyTab}, input.Key{Name: input.KeyEnter}
	for _, size := range [][2]int{{4, 12}, {60, 5}} {
		p := &Picker{Items: []string{"alpha"}, Ticked: map[string]bool{}, TickedMarker: "[x] ", UntickedMarker: "[ ] "}
		p.Draw(screen.NewFrame(size[0], size[1]))
		p.Key(tab)
		if done, _ := p.Key(enter); done || len(p.Ticked) > 0 {
			t.Errorf("%v: done %v, ticked %v", size, done, p.Ticked)
		}
		p.Key(input.Key{Rune: 'z'}) // no match and no tick: nothing to hide
		p.Draw(screen.NewFrame(size[0], size[1]))
		if done, ok := p.Key(enter); !done || !ok {
			t.Errorf("%v: an empty answer: %v %v", size, done, ok)
		}
	}
}

// Between a change of the items and the next Draw, a key is about the answer
// that the user sees.
func TestPickerKeysAfterChangedItems(t *testing.T) {
	tab, enter := input.Key{Name: input.KeyTab}, input.Key{Name: input.KeyEnter}
	draw := func(p *Picker) *Picker { p.Draw(screen.NewFrame(60, 12)); return p }
	multi := func() *Picker {
		p := &Picker{Items: []string{"alpha", "beta"}, Ticked: map[string]bool{}}
		p.Key(input.Key{Name: input.KeyDown})
		return draw(p)
	}
	p := multi()
	p.Items = []string{"alpha", "gamma"}
	p.Key(tab)
	p.Key(tab)
	if len(p.Ticked) != 0 {
		t.Errorf("Tab after beta is gone ticks %v", p.Ticked)
	}
	draw(p).Key(tab)
	if ticked(p) != "gamma" {
		t.Errorf("Tab after the draw ticks %v", p.Ticked)
	}
	p = multi()
	p.Items = []string{"beta", "alpha"}
	p.Key(tab)
	if ticked(p) != "beta" {
		t.Errorf("Tab after a swap ticks %v", p.Ticked)
	}

	p = &Picker{Items: []string{"alpha"}, Other: true}
	p.Paste("al\n")
	if text, ok := p.Typed(); ok || p.Choice() != "alpha" {
		t.Errorf("paste selects %q %q", p.Choice(), text)
	}
	draw(p)
	p.Items = nil
	if done, _ := p.Key(enter); done {
		t.Error("Enter takes the text after alpha is gone")
	}
	if done, ok := draw(p).Key(enter); !done || !ok {
		t.Error("Enter after the draw does not take the text")
	}

	p = &Picker{Items: []string{"alpha"}, Other: true}
	p.Paste("red")
	draw(p)
	p.Items = []string{"redwood"}
	if done, ok := p.Key(enter); !done || !ok || p.Choice() != "" {
		t.Errorf("Enter on the text gives %v %v %q", done, ok, p.Choice())
	}
	// Typed keys are about the new items, also without a Draw between them.
	p = draw(&Picker{Items: []string{"alpha", "beta"}, Other: true})
	p.Key(input.Key{Rune: 'b'})
	if done, _ := p.Key(enter); !done || p.Choice() != "beta" {
		t.Errorf("b and Enter: %v %q", done, p.Choice())
	}
}

// What the last Draw had no room for is not ticked or confirmed, also if a key
// changed the list since.
func TestPickerAnswerWithoutRoom(t *testing.T) {
	tab, enter := input.Key{Name: input.KeyTab}, input.Key{Name: input.KeyEnter}
	style := Style{Marker: "  ", SelectedMarker: "> "}
	for cols, want := range map[int]string{11: "", 12: "漢字"} {
		p := &Picker{Items: []string{"漢字"}, Ticked: map[string]bool{}, TickedMarker: "[x] ", UntickedMarker: "[ ] ", Style: style}
		p.Draw(screen.NewFrame(cols, 12))
		p.Key(tab)
		if ticked(p) != want {
			t.Errorf("%d columns: ticked %q", cols, ticked(p))
		}
		p2 := &Picker{Other: true, Style: style}
		p2.Paste("red")
		p2.Draw(screen.NewFrame(cols, 12))
		if done, _ := p2.Key(enter); done != (want != "") {
			t.Errorf("%d columns: Enter on the text: done %v", cols, done)
		}
	}
	p := &Picker{Items: []string{"alpha"}, Ticked: map[string]bool{}}
	p.Key(input.Key{Rune: 'z'})
	p.Draw(screen.NewFrame(60, 5))
	p.Key(input.Key{Name: input.KeyBackspace})
	p.Key(tab)
	if done, _ := p.Key(enter); done || len(p.Ticked) > 0 {
		t.Errorf("after the filter changed: done %v, ticked %v", done, p.Ticked)
	}
}

// A key or a paste that changes nothing does not make an answer known that the
// user does not see yet.
func TestPickerIdleKeysAfterChangedItems(t *testing.T) {
	idle := map[string]func(p *Picker){
		"backspace":   func(p *Picker) { p.Key(input.Key{Name: input.KeyBackspace}) },
		"left":        func(p *Picker) { p.Key(input.Key{Name: input.KeyLeft}) },
		"empty paste": func(p *Picker) { p.Paste("\t") },
		"up":          func(p *Picker) { p.Key(input.Key{Name: input.KeyUp}) },
		"down":        func(p *Picker) { p.Key(input.Key{Name: input.KeyDown}) },
		"page down":   func(p *Picker) { p.Key(input.Key{Name: input.KeyPageDown}) },
		"wheel up":    func(p *Picker) { p.Mouse(input.Mouse{Press: true, Wheel: -1}) },
		"wheel down":  func(p *Picker) { p.Mouse(input.Mouse{Press: true, Wheel: 1}) },
	}
	for name, do := range idle {
		p := &Picker{Items: []string{"alpha"}, Other: true}
		p.Draw(screen.NewFrame(60, 12))
		p.Items = []string{"gamma", "delta"}
		do(p)
		if done, _ := p.Key(input.Key{Name: input.KeyEnter}); done {
			t.Errorf("%s: Enter takes %q", name, p.Choice())
		}
		// It also does not change what the next edit selects.
		p = &Picker{Items: []string{"alpha", "beta"}, Other: true}
		p.Key(input.Key{Rune: 'a'})
		p.Draw(screen.NewFrame(60, 12))
		p.Items = []string{"gamma", "camel"}
		if name != "backspace" {
			do(p)
			p.Key(input.Key{Rune: 'm'})
			if p.Choice() != "gamma" {
				t.Errorf("%s and an edit: selected %q", name, p.Choice())
			}
		}
		p = &Picker{Items: []string{"alpha"}, Ticked: map[string]bool{}}
		p.Draw(screen.NewFrame(60, 12))
		p.Items = []string{"gamma", "delta"}
		do(p)
		p.Key(input.Key{Name: input.KeyTab})
		if len(p.Ticked) > 0 {
			t.Errorf("%s: Tab ticks %v", name, p.Ticked)
		}
	}
	p := &Picker{Items: []string{"alpha"}, Other: true}
	p.Draw(screen.NewFrame(60, 12))
	p.Key(input.Key{Name: input.KeyTab})
	p.Items = []string{"gamma"}
	p.Key(input.Key{Name: input.KeyTab}) // no key of this picker
	if done, _ := p.Key(input.Key{Name: input.KeyEnter}); done {
		t.Errorf("tab: Enter takes %q", p.Choice())
	}
}

// The end of a long typed answer stays in view, as the user edits it there.
func TestPickerOtherShowsTheEnd(t *testing.T) {
	p := &Picker{Other: true}
	p.Paste("/home/me/projects/some/long/folder/界界/production.toml")
	f := screen.NewFrame(40, 12)
	p.Draw(f)
	if all := frameText(f); !strings.Contains(all, "search: ") || !strings.Contains(all, "production.toml") {
		t.Errorf("no end of the text in\n%s", all)
	}
}

// A very long typed text does not slow the draw.
func TestPickerOtherDrawsALongTextFast(t *testing.T) {
	p := &Picker{Other: true}
	p.Paste(strings.Repeat("x", 100_000) + "end")
	f := screen.NewFrame(40, 12)
	start := time.Now()
	p.Draw(f)
	if d := time.Since(start); d > time.Second || !strings.Contains(frameText(f), "xend") {
		t.Errorf("the draw took %v", d)
	}
}
