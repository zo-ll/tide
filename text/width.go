// Package text measures and wraps text in terminal cells.
package text

// DisplayWidth returns the visible cell width of s, honoring combining marks
// and East-Asian wide/fullwidth runes.
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}

// RuneWidth returns the number of cells that r takes: 0, 1 or 2.
func RuneWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 32 || (r >= 0x7f && r < 0xa0):
		return 0
	case IsCombining(r):
		return 0
	case isWideRune(r):
		return 2
	default:
		return 1
	}
}

// IsCombining reports whether r joins the character before it.
func IsCombining(r rune) bool {
	switch {
	case r >= 0x0300 && r <= 0x036f:
	case r >= 0x1ab0 && r <= 0x1aff:
	case r >= 0x1dc0 && r <= 0x1dff:
	case r >= 0x20d0 && r <= 0x20ff:
	case r >= 0xfe20 && r <= 0xfe2f:
	default:
		return false
	}
	return true
}

func isWideRune(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f:
	case r >= 0x2329 && r <= 0x232a:
	case r >= 0x2e80 && r <= 0xa4cf:
	case r >= 0xac00 && r <= 0xd7a3:
	case r >= 0xf900 && r <= 0xfaff:
	case r >= 0xfe10 && r <= 0xfe19:
	case r >= 0xfe30 && r <= 0xfe6f:
	case r >= 0xff00 && r <= 0xff60:
	case r >= 0xffe0 && r <= 0xffe6:
	case r >= 0x1f300 && r <= 0x1faff:
	case r >= 0x20000 && r <= 0x3fffd:
	default:
		return false
	}
	return true
}
