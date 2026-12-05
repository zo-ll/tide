package tide

import (
	"strings"
	"testing"
)

// keys turns a script into keys: runes are typed, the names in braces,
// such as {down}, are named keys, and {^u} is Ctrl+U.
func keys(script string) []Key {
	var out []Key
	for script != "" {
		if script[0] == '{' {
			end := strings.IndexByte(script, '}')
			if name := script[1:end]; name[0] == '^' {
				out = append(out, Key{Rune: rune(name[1]), Mods: ModCtrl})
			} else {
				out = append(out, Key{Name: name})
			}
			script = script[end+1:]
			continue
		}
		r := []rune(script)[0]
		out = append(out, Key{Rune: r})
		script = script[len(string(r)):]
	}
	return out
}

// run feeds keys to a widget until it is done, and fails if it never is.
func run(t *testing.T, key func(Key) (bool, bool), script string) bool {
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

func TestPromptIgnoresCtrlAltEdits(t *testing.T) {
	p := NewPrompt("t", "", "ab cd")
	for _, r := range "uw" {
		p.Key(Key{Rune: r, Mods: ModCtrl | ModAlt})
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

func TestWidgetsDrawInTheMiddle(t *testing.T) {
	f := NewFrame(40, 12)
	p := NewPrompt("Rename", "name: ", "ab")
	p.Draw(f)
	row := ""
	for x := 0; x < f.Cols; x++ {
		row += f.At(x, f.Cursor.Y).Ch
	}
	if !strings.Contains(row, "│name: ab") || !f.Cursor.Visible || f.At(f.Cursor.X-1, f.Cursor.Y).Ch != "b" {
		t.Fatalf("row %q, cursor %+v", row, f.Cursor)
	}
	// A frame smaller than the box must not panic.
	(&Picker{Title: "t", Items: []string{"a"}}).Draw(NewFrame(3, 2))
	(&Confirm{Question: "q"}).Draw(NewFrame(0, 0))
}

func TestDrawBoxEmitsBorders(t *testing.T) {
	var b strings.Builder
	DrawBox(&b, 1, 1, 10, 5, "title")
	got := b.String()
	if !strings.Contains(got, "+--------+") {
		t.Fatalf("missing top border: %q", got)
	}
	if !strings.Contains(got, "| title") {
		t.Fatalf("missing title: %q", got)
	}
}

func TestViewportScrollAndClamp(t *testing.T) {
	v := &Viewport{Height: 3}
	v.SetLines([]string{"a", "b", "c", "d", "e"})
	if got := v.Visible(); len(got) != 3 || got[0] != "a" {
		t.Fatalf("visible = %#v", got)
	}
	v.Scroll(1)
	if got := v.Visible(); got[0] != "b" {
		t.Fatalf("after scroll visible = %#v", got)
	}
	v.Scroll(100) // clamp
	if got := v.Visible(); got[len(got)-1] != "e" {
		t.Fatalf("after over-scroll visible = %#v", got)
	}
	v.Scroll(-100) // clamp to top
	if got := v.Visible(); got[0] != "a" {
		t.Fatalf("after under-scroll visible = %#v", got)
	}
}

func TestViewportBottom(t *testing.T) {
	v := &Viewport{Height: 2}
	v.SetLines([]string{"a", "b", "c", "d"})
	v.Bottom()
	if got := v.Visible(); len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Fatalf("bottom visible = %#v", got)
	}
}

func TestHeaderLinePadsTwoColumns(t *testing.T) {
	var b strings.Builder
	HeaderLine(&b, "left", "right", 20, 1, 1)
	got := b.String()
	if !strings.Contains(got, "left") || !strings.Contains(got, "right") {
		t.Fatalf("missing columns: %q", got)
	}
}

func TestHeaderLineDropsRightWhenNoRoom(t *testing.T) {
	var b strings.Builder
	HeaderLine(&b, "a very long left side", "r", 10, 1, 1)
	got := b.String()
	// width 10, left is 21 wide -> clipped to ~8 cells; right won't fit
	if strings.Contains(got, "r") && strings.Contains(got, "right") {
		t.Fatalf("right should not render when no room: %q", got)
	}
}

func TestConfirmIgnoresCtrlY(t *testing.T) {
	c := &Confirm{Question: "destroy?"}
	if done, _ := c.Key(Key{Rune: 'y', Mods: ModCtrl}); done {
		t.Fatal("Ctrl+Y answered the question")
	}
	if done, yes := c.Key(Key{Name: KeyEnter}); !done || yes {
		t.Fatal("the selection left No")
	}
}

// A text wider than the field scrolls inside the box, with the cursor in
// view, and no widget writes over its right border.
func TestWidgetTextStaysInsideTheBox(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	for _, w := range []interface{ Draw(*Frame) }{
		NewPrompt("Rename", "name: ", long),
		&Picker{Title: "t", Items: []string{long}},
		&Confirm{Question: long},
	} {
		f := NewFrame(30, 12)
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
			p.Key(Key{Name: KeyBackspace})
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
	p.Draw(NewFrame(40, 6)) // two inner rows: the search field and one item
	p.Key(Key{Name: KeyDown})
	p.Draw(NewFrame(40, 6))
	if done, ok := p.Key(Key{Name: KeyEnter}); !done || !ok || p.Choice() != "two" {
		t.Fatal("the shown item was not picked")
	}
	q := &Picker{Items: []string{"one"}}
	q.Draw(NewFrame(40, 5)) // one inner row: no room for an item
	if done, _ := q.Key(Key{Name: KeyEnter}); done {
		t.Fatal("Enter picked an item that was not shown")
	}
}
