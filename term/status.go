package term

import (
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// Status is what a program tells the terminal about its work, in the program
// status protocol (OSC 7501):
// https://www.superlogical.com/rex/docs/build/program-status
type Status struct {
	// ID names the record that the report replaces, such as "build/test", or ""
	// for that of the program itself.
	ID string
	// State is idle, working, done, blocked or error. The state clear removes
	// the record and those below it.
	State string
	Kind  string // what a blocked program waits for: permission, question, auth or ""
	App   string // a stable name of the program, such as "cargo", or ""
	Title string // a short label for people, or ""
	Msg   string // one line of text for people, or ""
}

// The protocol refuses a report with a longer text, in bytes.
const (
	maxStatusTitle = 192
	maxStatusMsg   = 2048
)

// QueryStatus asks the terminal if it takes the reports of ReportStatus. If it
// does, input.Events returns an EventStatus. Other terminals do not answer.
func QueryStatus(w io.Writer) error {
	_, err := io.WriteString(w, "\x1b]7501;?\x1b\\")
	return err
}

// ReportStatus tells the terminal the status of a program. The terminal decides
// how to show it. Terminals that do not know it ignore it. ReportStatus removes
// control characters from the texts, cuts long ones, and leaves out a Kind or an
// App that the protocol does not allow. For such a State or ID, ReportStatus writes
// nothing and returns an error.
func ReportStatus(w io.Writer, s Status) error {
	if s.State == "" || !statusWord(s.State, 32) {
		return fmt.Errorf("term: %q is no state for a program status", s.State)
	}
	if s.ID != "" && !ValidStatusID(s.ID) {
		return fmt.Errorf("term: %q is no ID for a program status", s.ID)
	}
	if !statusWord(s.Kind, 32) {
		s.Kind = ""
	}
	if !statusWord(s.App, 32) {
		s.App = ""
	}
	var sb strings.Builder
	sb.WriteString("\x1b]7501;state=" + s.State)
	for _, p := range [][2]string{{"id", s.ID}, {"kind", s.Kind}, {"app", s.App},
		{"title", statusText(s.Title, maxStatusTitle)}, {"msg", statusText(s.Msg, maxStatusMsg)}} {
		if p[1] != "" {
			sb.WriteString(":" + p[0] + "=" + p[1])
		}
	}
	sb.WriteString("\x1b\\")
	_, err := io.WriteString(w, sb.String())
	return err
}

// ValidStatusID reports whether id can name a record other than that of the
// program itself: 1 to 8 parts with a / between them, and 128 bytes at most. Each
// part has 1 to 32 ASCII letters, digits, or characters of "_.+-".
func ValidStatusID(id string) bool {
	parts := strings.Split(id, "/")
	for _, p := range parts {
		if p == "" || !statusWord(p, 32) {
			return false
		}
	}
	return len(parts) <= 8 && len(id) <= 128
}

func statusWord(s string, limit int) bool {
	return len(s) <= limit && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("_.+-", r)
	})
}

func statusText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if len(s) > limit {
		for !utf8.RuneStart(s[limit]) {
			limit--
		}
		s = s[:limit]
	}
	return base64.StdEncoding.EncodeToString([]byte(s))
}
