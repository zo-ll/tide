// Package widget has modal widgets, a text field and a spinner.
//
// The modal widgets do not block and do not read input. The host app keeps
// a widget while it is open, gives it each key from its own event loop with
// Key, and draws it over its own frame with Draw. Key reports done once the
// user confirmed or cancelled; the host then closes the widget. A Picker also
// takes the mouse, with Mouse.
package widget

import (
	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
)

// Style is the look of a modal widget: Picker, Prompt or Confirm. tide has no
// look of its own, and no default: the program gives every glyph and every
// SGR. A field left empty draws nothing extra: no glyph and no style.
//
// An SGR is a full escape sequence, such as "\x1b[7m", or "" for the
// terminal's default style.
type Style struct {
	Border    screen.BoxGlyphs // the lines and corners of the box
	BorderSGR string
	TitleSGR  string // the title on the top border
	TextSGR   string // the inside of the box and its text
	FieldSGR  string // the text field of a Prompt
	// Marker goes before each item of a Picker, and SelectedMarker before the
	// selected one, such as "  " and "> ". Give them the same width.
	Marker, SelectedMarker string
	// Ticked goes before each item that is ticked in a Picker with several
	// choices, and Unticked before the others, such as "[x] " and "[ ] ".
	Ticked, Unticked string
	SelectedSGR      string // the selected item of a Picker, the selected answer of a Confirm
}

// modalBox clears a box with a border and a title in the middle of f, at
// most maxW columns wide with rows inner rows. It returns the inner area,
// which has one blank column on each side.
func modalBox(f *screen.Frame, s Style, maxW, rows int, title string) (x, y, w, h int) {
	w = min(maxW, f.Cols-4)
	h = min(rows, f.Rows-4)
	x, y = (f.Cols-w)/2, (f.Rows-h)/2
	f.Fill(x-2, y-1, w+4, h+2, screen.Cell{SGR: s.TextSGR})
	f.Box(x-2, y-1, w+4, h+2, s.Border, s.BorderSGR)
	if title != "" {
		f.Text(x, y-1, " "+title+" ", s.TitleSGR)
	}
	return x, y, w, h
}

// fit cuts s to at most w display columns.
func fit(s string, w int) string { return text.Clip(s, w) }

// cutLast splits s before its last character, as the user sees it.
func cutLast(s string) (rest, last string) {
	i := 0
	for {
		ch, _ := text.Grapheme(s[i:])
		if i+len(ch) == len(s) {
			return s[:i], ch
		}
		i += len(ch)
	}
}
