package term

import (
	"bytes"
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

func TestKittyKeysRestoredOnClose(t *testing.T) {
	var out bytes.Buffer
	term := &Terminal{Out: &out}
	if err := term.EnableKittyKeys(KittyDisambiguate); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "\x1b[>1u\x1b[<u" {
		t.Fatalf("got %q", got)
	}
}

func TestMouseDragDisabledWithMouse(t *testing.T) {
	var out bytes.Buffer
	term := &Terminal{Out: &out}
	if err := term.EnableMouseDrag(); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	want := "\x1b[?1000h\x1b[?1006h\x1b[?1002h\x1b[?1002l\x1b[?1000l\x1b[?1006l"
	if got := out.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
