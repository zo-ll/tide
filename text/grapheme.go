package text

import "unicode/utf8"

// Grapheme returns the first character of s as a user sees it, which can be
// several runes, and the number of cells that it takes. A control character is
// a character of width 0. For an empty s it returns "" and 0.
//
// These sequences are one character:
//
//   - a rune and the runes after it that IsCombining reports, such as e and
//     U+0301. With U+FE0F, an emoji or a keycap takes two cells.
//   - an emoji with a skin tone
//   - emoji that U+200D (ZWJ) joins, such as a family
//   - two regional indicators, which show as a flag
//   - an emoji and tag characters, such as the flag of Scotland
//
// Other sequences are several characters: Hangul from separate jamo, and
// letters with spacing marks (Mc), which Indic scripts use. U+FE0E does not
// make an emoji narrow.
//
// Not all terminals draw these sequences as one character. Frame.Flush keeps
// the rest of the row in its place in those terminals too.
func Grapheme(s string) (ch string, width int) {
	first, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return "", 0
	}
	width = RuneWidth(first)
	if n == 1 && (len(s) == 1 || s[1] < utf8.RuneSelf) || width == 0 && !IsCombining(first) {
		return s[:n], width
	}
	emoji := isEmoji(first)
	if isRegional(first) {
		if r, size := utf8.DecodeRuneInString(s[n:]); isRegional(r) {
			n += size
			width = 2
		}
	}
	for n < len(s) {
		r, size := utf8.DecodeRuneInString(s[n:])
		switch {
		case r == 0x200d && emoji:
			if next, nextSize := utf8.DecodeRuneInString(s[n+size:]); isEmoji(next) {
				size += nextSize
				width = 2
			}
		case r == 0xfe0f && (emoji || isKeycap(first)):
			width = 2
		case IsCombining(r):
		case emoji && r >= 0x1f3fb && r <= 0x1f3ff: // skin tones
			width = 2
		case emoji && r >= 0xe0020 && r <= 0xe007f: // tags
		default:
			return s[:n], width
		}
		n += size
	}
	return s[:n], width
}

// Clip returns the start of s that fits in width cells. It cuts no character
// in two.
func Clip(s string, width int) string {
	end := 0
	for end < len(s) {
		ch, w := Grapheme(s[end:])
		if width -= w; width < 0 {
			break
		}
		end += len(ch)
	}
	return s[:end]
}

func isRegional(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

func isKeycap(r rune) bool { return r >= '0' && r <= '9' || r == '#' || r == '*' }

// isEmoji reports whether r can be a part of an emoji sequence. It is true for
// whole blocks of symbols, because only the sequences that Grapheme knows
// depend on it.
func isEmoji(r rune) bool {
	switch {
	case r == 0xa9 || r == 0xae || r == 0x203c || r == 0x2049 || r == 0x2122 || r == 0x2139 || r == 0x24c2:
	case r >= 0x2190 && r <= 0x21ff: // arrows
	case r >= 0x2300 && r <= 0x23ff: // technical symbols
	case r >= 0x25a0 && r <= 0x27bf: // shapes, symbols, dingbats
	case r >= 0x2900 && r <= 0x297f: // arrows
	case r >= 0x2b00 && r <= 0x2bff: // arrows and stars
	case r >= 0x1f000 && r <= 0x1faff && !isRegional(r):
	default:
		return false
	}
	return true
}
