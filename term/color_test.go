package term

import (
	"strings"
	"testing"
)

func TestQueryColorsAsksForTheBackgroundLast(t *testing.T) {
	var sb strings.Builder
	if err := QueryColors(&sb); err != nil {
		t.Fatal(err)
	}
	got := sb.String()
	if !strings.HasPrefix(got, "\x1b]4;0;?\x1b\\") || !strings.HasSuffix(got, "\x1b]11;?\x1b\\") || strings.Count(got, "?") != 19 {
		t.Errorf("got %q", got)
	}
}

func TestThemeReportsEndOnClose(t *testing.T) {
	var sb strings.Builder
	term := &Terminal{Out: &sb}
	if err := term.EnableThemeReports(); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if got := sb.String(); got != "\x1b[?2031h\x1b[?2031l" {
		t.Errorf("got %q", got)
	}
}

func TestFocusReports(t *testing.T) {
	var sb strings.Builder
	term := &Terminal{Out: &sb}
	if err := term.EnableFocusReports(); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if got := sb.String(); got != "\x1b[?1004h\x1b[?1004l" {
		t.Errorf("got %q", got)
	}
}
