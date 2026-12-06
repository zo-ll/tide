package input

import (
	"strconv"
	"strings"
)

// EscapeKind is the normalized name of a terminal escape/mouse sequence.
//
// Deprecated: Use Input.Events or Decode, which return Key and Mouse events.
type EscapeKind string

// The kinds that ReadEscape returns.
//
// Deprecated: Use Input.Events or Decode, which return Key and Mouse events.
const (
	EscUp       EscapeKind = "up"
	EscDown     EscapeKind = "down"
	EscLeft     EscapeKind = "left"
	EscRight    EscapeKind = "right"
	EscHome     EscapeKind = "home"
	EscEnd      EscapeKind = "end"
	EscPageUp   EscapeKind = "page-up"
	EscPageDown EscapeKind = "page-down"
	EscScrollUp EscapeKind = "scroll-up"
	EscScrollDn EscapeKind = "scroll-down"
	EscMouse    EscapeKind = "mouse"
	EscCancel   EscapeKind = "cancel"
)

// ReadEscape consumes a full escape sequence following an ESC (0x1b) byte that
// has already been read. next is the byte source (typically Input.Next or a
// wrapper that also pumps other event channels). It returns the normalized
// kind and, for mouse sequences, the raw text. For a plain ESC with no
// bracketed follow-up it returns EscCancel so callers can treat it as a
// cancel/drain signal.
//
// Deprecated: ReadEscape blocks after a lone Escape until the next key
// arrives, and it reports most keys as EscCancel. Use Input.Events or
// Decode: they time out a lone Escape (EscTimeout), and they support kitty
// CSI u key sequences.
func ReadEscape(next func() (byte, error)) (EscapeKind, string, error) {
	first, err := next()
	if err != nil {
		return EscCancel, "", err
	}
	if first == 'b' {
		return EscPageUp, "", nil
	}
	if first == 'f' {
		return EscPageDown, "", nil
	}
	if first != '[' && first != 'O' {
		return EscCancel, "", nil
	}
	seq := []byte{first}
	for len(seq) < 64 {
		b, err := next()
		if err != nil {
			return EscCancel, string(seq), err
		}
		seq = append(seq, b)
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '~' {
			break
		}
	}
	s := string(seq)
	if strings.HasPrefix(s, "[<") {
		return parseSGRMouse(s)
	}
	switch s {
	case "[A", "OA":
		return EscUp, "", nil
	case "[B", "OB":
		return EscDown, "", nil
	case "[C", "OC":
		return EscRight, "", nil
	case "[D", "OD":
		return EscLeft, "", nil
	case "[H", "OH", "[1~":
		return EscHome, "", nil
	case "[F", "OF", "[4~":
		return EscEnd, "", nil
	case "[5~":
		return EscPageUp, "", nil
	case "[6~":
		return EscPageDown, "", nil
	default:
		return EscCancel, s, nil
	}
}

// parseSGRMouse decodes an SGR mouse sequence of the form [<button;x;y{M,m}.
// Wheel buttons are 64 (up) and 65 (down); other buttons are reported as a
// generic mouse event carrying the raw sequence text.
func parseSGRMouse(seq string) (EscapeKind, string, error) {
	if !strings.HasSuffix(seq, "M") && !strings.HasSuffix(seq, "m") {
		return EscCancel, seq, nil
	}
	body := strings.TrimPrefix(seq, "[<")
	body = strings.TrimSuffix(strings.TrimSuffix(body, "M"), "m")
	parts := strings.Split(body, ";")
	if len(parts) != 3 {
		return EscCancel, seq, nil
	}
	button, err := strconv.Atoi(parts[0])
	if err != nil {
		return EscCancel, seq, nil
	}
	switch button {
	case 64:
		return EscScrollUp, seq, nil
	case 65:
		return EscScrollDn, seq, nil
	default:
		return EscMouse, seq, nil
	}
}
