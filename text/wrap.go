package text

import "strings"

// Wrap wraps one line of text to width display cells.
func Wrap(text string, width int) []string { return wrapLineFromRunes([]rune(text), width) }

// WrapPlain wraps text by paragraph (newline-separated), with each paragraph
// wrapped to width display cells. Empty paragraphs produce a single blank
// line. It is the paragraph-aware counterpart to Wrap, which wraps a single
// line.
func WrapPlain(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		wrapped := Wrap(para, width)
		if len(wrapped) == 0 {
			out = append(out, "")
			continue
		}
		out = append(out, wrapped...)
	}
	return out
}

func isWordSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n'
}

// wrapLineFromRunes wraps runes to width display cells, preferring word
// (whitespace) boundaries and hard-wrapping long words. It backs Wrap and
// WrapPlain.
func wrapLineFromRunes(runes []rune, width int) []string {
	if width <= 1 || len(runes) == 0 {
		return []string{string(runes)}
	}
	var lines []string
	for len(runes) > 0 {
		used := 0
		cut := 0
		lastSpace := -1
		for cut < len(runes) {
			rw := RuneWidth(runes[cut])
			if rw < 0 {
				rw = 0
			}
			if cut > 0 && used+rw > width {
				break
			}
			used += rw
			if isWordSpace(runes[cut]) {
				lastSpace = cut
			}
			cut++ // go on when the line is full: marks can follow
		}
		if cut >= len(runes) {
			lines = append(lines, string(runes))
			break
		}
		if lastSpace > 0 {
			lines = append(lines, string(trimRightSpaces(runes[:lastSpace])))
			runes = trimLeftSpaces(runes[lastSpace+1:])
			continue
		}
		if cut == 0 {
			cut = 1
		}
		lines = append(lines, string(runes[:cut]))
		runes = runes[cut:]
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func trimLeftSpaces(runes []rune) []rune {
	for len(runes) > 0 && isWordSpace(runes[0]) {
		runes = runes[1:]
	}
	return runes
}

func trimRightSpaces(runes []rune) []rune {
	for len(runes) > 0 && isWordSpace(runes[len(runes)-1]) {
		runes = runes[:len(runes)-1]
	}
	return runes
}
