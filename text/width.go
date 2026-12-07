// Package text measures and wraps text in terminal cells.
package text

import "unicode"

//go:generate go run gen.go

// DisplayWidth returns the visible cell width of s: the sum of the widths of
// its characters, as Grapheme returns them.
func DisplayWidth(s string) int {
	w := 0
	for s != "" {
		ch, cw := Grapheme(s)
		w += cw
		s = s[len(ch):]
	}
	return w
}

// RuneWidth returns the number of cells that r takes: 2 for a rune with the
// East Asian Width W or F, which most emoji have, 0 for a control character
// and for a rune that IsCombining reports, and 1 for all others. The width of
// a sequence of runes can be different from the sum: see Grapheme.
func RuneWidth(r rune) int {
	switch {
	case r < 0x20 || (r >= 0x7f && r < 0xa0):
		return 0
	case r < 0x300: // before the first mark and the first wide rune
		return 1
	case IsCombining(r):
		return 0
	case unicode.Is(wide, r):
		return 2
	default:
		return 1
	}
}

// IsCombining reports whether r joins the character before it and takes no
// cell of its own: a nonspacing or enclosing mark (Mn, Me), which includes
// the variation selectors, or a zero width space, joiner or non-joiner.
func IsCombining(r rune) bool {
	return r >= 0x200b && r <= 0x200d || unicode.In(r, unicode.Mn, unicode.Me)
}
