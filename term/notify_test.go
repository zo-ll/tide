package term

import (
	"strings"
	"testing"
)

func TestNotify(t *testing.T) {
	var sb strings.Builder
	if err := Notify(&sb, "a;b\x1b\\", "c;d\a\u009c \u00e8"); err != nil {
		t.Fatal(err)
	}
	if got, want := sb.String(), "\x1b]777;notify;a,b\\;c;d \u00e8\x1b\\"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
