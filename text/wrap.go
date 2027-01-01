package text

import "strings"

// Wrap wraps one line of text to width display cells. It cuts no character in
// two, as Grapheme returns them.
func Wrap(text string, width int) []string {
	text = string([]rune(text)) // invalid bytes become U+FFFD
	var chars []string
	for text != "" {
		ch, _ := Grapheme(text)
		chars = append(chars, ch)
		text = text[len(ch):]
	}
	return wrapLine(chars, width)
}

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

func isWordSpace(ch string) bool {
	return ch == " " || ch == "\t" || ch == "\n"
}

// wrapLine wraps characters to width display cells, preferring word
// (whitespace) boundaries and hard-wrapping long words. It backs Wrap and
// WrapPlain.
func wrapLine(chars []string, width int) []string {
	if width <= 1 || len(chars) == 0 {
		return []string{strings.Join(chars, "")}
	}
	var lines []string
	for len(chars) > 0 {
		used := 0
		cut := 0
		lastSpace := -1
		for cut < len(chars) {
			// A separator just past the right edge still ends the word that fits.
			if isWordSpace(chars[cut]) {
				lastSpace = cut
			}
			_, w := Grapheme(chars[cut])
			if cut > 0 && used+w > width {
				break
			}
			used += w
			cut++ // go on when the line is full: marks can follow
		}
		if cut >= len(chars) {
			lines = append(lines, strings.Join(chars, ""))
			break
		}
		if lastSpace > 0 {
			lines = append(lines, strings.Join(trimRightSpaces(chars[:lastSpace]), ""))
			chars = trimLeftSpaces(chars[lastSpace+1:])
			continue
		}
		lines = append(lines, strings.Join(chars[:cut], ""))
		chars = chars[cut:]
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func trimLeftSpaces(chars []string) []string {
	for len(chars) > 0 && isWordSpace(chars[0]) {
		chars = chars[1:]
	}
	return chars
}

func trimRightSpaces(chars []string) []string {
	for len(chars) > 0 && isWordSpace(chars[len(chars)-1]) {
		chars = chars[:len(chars)-1]
	}
	return chars
}
