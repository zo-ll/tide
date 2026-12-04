package tide

import (
	"strings"
	"testing"
)

func TestSetClipboard(t *testing.T) {
	var sb strings.Builder
	SetClipboard(&sb, "hi ✓")
	if got, want := sb.String(), "\x1b]52;c;aGkg4pyT\x1b\\"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
