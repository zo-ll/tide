// Drawing helpers that write straight to the terminal, for apps that do not
// compose a Frame.

package screen

import (
	"io"
	"strings"

	"github.com/zo-ll/tide/term"
	"github.com/zo-ll/tide/text"
)

// WriteClipped moves to (row,col), clears the line, and writes s clipped to
// width display cells. It is the shared primitive for frame-based rendering
// where every cell is painted at an absolute position. Some terminals draw each
// rune of an emoji sequence on its own, so WriteClipped counts the cells of all
// its runes: s does not go past width in any terminal.
func WriteClipped(w io.Writer, row, col, width int, s string) {
	term.MoveTo(w, row, col)
	term.ClearLine(w)
	s = string([]rune(s)) // invalid bytes become U+FFFD
	end := 0
	for end < len(s) {
		ch, _ := text.Grapheme(s[end:])
		if width -= maxWidth(ch); width < 0 {
			break
		}
		end += len(ch)
	}
	_, _ = io.WriteString(w, s[:end])
}

// maxWidth returns the number of cells that s takes at most: for each character,
// as one character or rune by rune. WriteClipped clips with it.
func maxWidth(s string) int {
	w := 0
	for s != "" {
		ch, cells := text.Grapheme(s)
		w += max(cells, runeWidths(ch))
		s = s[len(ch):]
	}
	return w
}

// DrawBox draws a bordered modal frame with glyphs g and a title row under
// the top border, then a line across the box. An empty glyph draws a space.
// top/left are the corner coordinates, width/height the outer dimensions.
// The interior is not cleared row-by-row; callers fill content rows with
// WriteClipped. height must be >= 4 to fit top border, title/subtitle, a
// separator, at least one content row, and a bottom border.
func DrawBox(w io.Writer, top, left, width, height int, title string, g BoxGlyphs) {
	if width < 6 {
		width = 6
	}
	if height < 4 {
		height = 4
	}
	or := func(s string) string {
		if s == "" {
			return " "
		}
		return s
	}
	line := func(l, r string) string {
		return or(l) + strings.Repeat(or(g.Horizontal), width-2) + or(r)
	}
	WriteClipped(w, top, left, width, line(g.TopLeft, g.TopRight))
	WriteClipped(w, top+1, left, width, strings.TrimRight(or(g.Vertical)+" "+title, " "))
	WriteClipped(w, top+2, left, width, line(g.LeftJoin, g.RightJoin))
	for r := top + 3; r < top+height-1; r++ {
		WriteClipped(w, r, left, width, or(g.Vertical))
	}
	WriteClipped(w, top+height-1, left, width, line(g.BottomLeft, g.BottomRight))
}

// HeaderLine writes a two-column "left  right" help/status line padded to
// width and clipped. Used by command help and status rows.
func HeaderLine(w io.Writer, left, right string, width int, row, col int) {
	gap := 2
	line := left
	room := width - maxWidth(left) - maxWidth(right) - gap
	if room >= 0 {
		line = left + strings.Repeat(" ", room) + "  " + right
	}
	WriteClipped(w, row, col, width, line)
}
