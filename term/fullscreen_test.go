package term

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// failingWriter fails the write that contains fail.
type failingWriter struct {
	strings.Builder
	fail string
}

var errWrite = errors.New("write failed")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.fail != "" && strings.Contains(string(p), w.fail) {
		return 0, errWrite
	}
	return w.Builder.Write(p)
}

// WriteString hides the method of the Builder from io.WriteString.
func (w *failingWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }

func pipe(t *testing.T) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	return r
}

func TestOpenFullscreen(t *testing.T) {
	const (
		enter = "\x1b[?2004h\x1b[?1049h\x1b[H\x1b[2J"
		leave = "\x1b[0 q\x1b[?25h\x1b[?1049l\x1b[?2004l"
	)
	for _, c := range []struct {
		o          Fullscreen
		start, end string
	}{
		{Fullscreen{}, "", ""},
		{Fullscreen{Mouse: true, KittyKeys: KittyDisambiguate}, "\x1b[?1000h\x1b[?1006h\x1b[>1u", "\x1b[<u\x1b[?1000l\x1b[?1006l"},
		{Fullscreen{MouseDrag: true, AltScroll: true}, "\x1b[?1000h\x1b[?1006h\x1b[?1002h", "\x1b[?1002l\x1b[?1000l\x1b[?1006l"},
		{Fullscreen{AltScroll: true, ThemeReports: true, FocusReports: true}, "\x1b[?1007s\x1b[?1007h\x1b[?2031h\x1b[?1004h", "\x1b[?2031l\x1b[?1004l\x1b[?1007r"},
	} {
		var out strings.Builder
		term, err := OpenFullscreen(pipe(t), &out, c.o)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := out.String(), enter+c.start; got != want {
			t.Errorf("%+v: start %q, want %q", c.o, got, want)
		}
		out.Reset()
		if err := term.Close(); err != nil {
			t.Fatal(err)
		}
		if got, want := out.String(), c.end+leave; got != want {
			t.Errorf("%+v: end %q, want %q", c.o, got, want)
		}
		out.Reset()
		if err := term.Close(); err != nil || out.Len() > 0 {
			t.Errorf("%+v: the second Close wrote %q, error %v", c.o, out.String(), err)
		}
	}
}

func TestOpenFullscreenUndoesAfterAnError(t *testing.T) {
	out := &failingWriter{fail: "\x1b[>1u"}
	term, err := OpenFullscreen(pipe(t), out, Fullscreen{Mouse: true, KittyKeys: KittyDisambiguate})
	if term != nil || !errors.Is(err, errWrite) {
		t.Fatalf("terminal %v, error %v", term, err)
	}
	if want := "\x1b[?1000l\x1b[?1006l\x1b[0 q\x1b[?25h\x1b[?1049l\x1b[?2004l"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("got %q, want the end %q", out.String(), want)
	}
	if _, err := OpenFullscreen(nil, out, Fullscreen{}); err == nil {
		t.Error("no error without an input")
	}
}

// Close restores the alternate scroll mode of the terminal, also if the app
// turned it off before.
func TestCloseRestoresAltScroll(t *testing.T) {
	var out strings.Builder
	term := &Terminal{Out: &out}
	for _, step := range []func() error{term.EnableAltScroll, term.DisableAltScroll, term.EnableAltScroll, term.EnableMouse, term.Close, term.Close} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	want := "\x1b[?1007s\x1b[?1007h\x1b[?1007l\x1b[?1007h\x1b[?1007l\x1b[?1000h\x1b[?1006h\x1b[?1000l\x1b[?1006l\x1b[?1007r"
	if got := out.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
