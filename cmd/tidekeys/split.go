package main

import (
	"bytes"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zo-ll/tide/input"
)

const pasteStart, pasteEnd = "\x1b[200~", "\x1b[201~"

// split reads bytes from src and sends the bytes of each input to out: one
// character, one escape sequence or one paste. An app does not need this,
// because input.Events returns the events. tidekeys shows the bytes too.
func split(src <-chan byte, out chan<- string) {
	defer close(out)
	var buf []byte
	for {
		if string(buf) == pasteStart {
			for b := range src {
				if buf = append(buf, b); bytes.HasSuffix(buf, []byte(pasteEnd)) {
					break
				}
			}
			out <- string(buf)
			buf = nil
			continue
		}
		if n := unitLen(string(buf)); n > 0 {
			out <- string(buf[:n])
			buf = buf[n:]
			continue
		}
		// As input.Decode, wait only a short time for the rest of a sequence.
		var timeout <-chan time.Time
		if len(buf) > 0 {
			timeout = time.After(input.EscTimeout)
		}
		select {
		case b, ok := <-src:
			if !ok {
				if len(buf) > 0 {
					out <- string(buf)
				}
				return
			}
			buf = append(buf, b)
		case <-timeout:
			out <- string(buf)
			buf = nil
		}
	}
}

// unitLen returns the length of the first input in s, or 0 if its end is not
// in s yet. s is not a paste.
func unitLen(s string) int {
	switch {
	case s == "" || s == "\x1b":
		return 0
	case s[0] != 0x1b:
		return runeLen(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
		return 0
	case 'O':
		if len(s) < 3 {
			return 0
		}
		return 3
	case ']':
		// An answer starts with a number. Otherwise it is Alt+].
		if len(s) > 2 && (s[2] < '0' || s[2] > '9') {
			return 2
		}
		return max(endOf(s, "\x1b\\"), endOf(s, "\x07"))
	case 0x1b:
		return 2
	}
	if n := runeLen(s[1:]); n > 0 {
		return 1 + n
	}
	return 0
}

func endOf(s, end string) int {
	if i := strings.Index(s, end); i >= 0 {
		return i + len(end)
	}
	return 0
}

func runeLen(s string) int {
	if !utf8.FullRuneInString(s) {
		return 0
	}
	_, n := utf8.DecodeRuneInString(s)
	return n
}
