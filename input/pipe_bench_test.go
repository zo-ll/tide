package input_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/zo-ll/tide/input"
)

// pipeInput returns the events of an Input that reads a pipe, and the write
// end of the pipe.
func pipeInput(tb testing.TB) (<-chan input.Event, *os.File) {
	tb.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		tb.Fatal(err)
	}
	in := input.NewInput(r)
	evs := in.Events()
	tb.Cleanup(func() {
		w.Close()
		in.Stop()
		for range evs {
		}
	})
	return evs, w
}

// BenchmarkPipePaste writes a bracketed paste of 1 KiB, 64 KiB and 1 MiB to
// a pipe, and waits for its event from NewInput(...).Events(): the reads of
// the terminal, the pump and the decoder, as a program gets a paste.
func BenchmarkPipePaste(b *testing.B) {
	for _, size := range []int{1 << 10, 64 << 10, 1 << 20} {
		data := []byte("\x1b[200~" + strings.Repeat("x", size) + "\x1b[201~")
		b.Run(fmt.Sprintf("%dKiB", size>>10), func(b *testing.B) {
			evs, w := pipeInput(b)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if _, err := w.Write(data); err != nil {
					b.Fatal(err)
				}
				ev := <-evs
				if ev.Kind != input.EventPaste || len(ev.Paste) != size {
					b.Fatalf("event %v with %d bytes", ev.Kind, len(ev.Paste))
				}
			}
		})
	}
}

// BenchmarkPipeKey writes one key to a pipe and waits for its event: the
// time a typed key takes through NewInput(...).Events().
func BenchmarkPipeKey(b *testing.B) {
	evs, w := pipeInput(b)
	key := []byte("a")
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := w.Write(key); err != nil {
			b.Fatal(err)
		}
		if ev := <-evs; ev.Kind != input.EventKey || ev.Key.Rune != 'a' {
			b.Fatalf("event %v", ev)
		}
	}
}
