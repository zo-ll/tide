package input_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zo-ll/tide/input"
)

// decodeCount sends data through the byte-channel API, one byte per send
// into a channel of 128 bytes, and counts the events.
func decodeCount(data []byte) int {
	src := make(chan byte, 128)
	out := input.Decode(src)
	go func() {
		for _, c := range data {
			src <- c
		}
		close(src)
	}()
	n := 0
	for range out {
		n++
	}
	return n
}

// Bursts of input: typed text, runes of two bytes, SGR mouse motion, keys
// with modifiers, and a bracketed paste.
func BenchmarkDecode(b *testing.B) {
	var mouse strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&mouse, "\x1b[<35;%d;%dM", 10+i%100, 5+i%30)
	}
	cases := []struct {
		name string
		data []byte
	}{
		{"ascii-1000", []byte(strings.Repeat("ls -la /tmp\r", 84)[:1000])},
		{"utf8-1000runes", []byte(strings.Repeat("é", 1000))},
		{"mouse-1000", []byte(mouse.String())},
		{"csi-keys-1000", []byte(strings.Repeat("\x1b[1;3A", 1000))}, // alt+up
		{"paste-1KiB", []byte("\x1b[200~" + strings.Repeat("x", 1<<10) + "\x1b[201~")},
		{"paste-64KiB", []byte("\x1b[200~" + strings.Repeat("x", 64<<10) + "\x1b[201~")},
		{"paste-1MiB", []byte("\x1b[200~" + strings.Repeat("x", 1<<20) + "\x1b[201~")},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			events := 0
			for range b.N {
				events = decodeCount(c.data)
			}
			b.ReportMetric(float64(events), "events")
		})
	}
}
