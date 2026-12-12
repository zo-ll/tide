package screen_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/zo-ll/tide/screen"
)

// benchFrame is a frame like a terminal multiplexer draws: two panes of text
// in a few colors with a border of ┃ between them, and a status line.
func benchFrame(cols, rows int) *screen.Frame {
	f := screen.NewFrame(cols, rows)
	sgrs := []string{"", "\x1b[38;5;2m", "\x1b[1;34m", "\x1b[38;5;245m"}
	for y := 0; y < rows-1; y++ {
		line := fmt.Sprintf("%04d build: compiling task 1234567890 src/internal/pkg/file_%d.go ok", y, y)
		for x := 0; x < cols/2-1 && x < len(line); x++ {
			f.Set(x, y, screen.Cell{Ch: line[x : x+1], SGR: sgrs[(x/6)%len(sgrs)]})
		}
		f.Set(cols/2-1, y, screen.Cell{Ch: "┃", SGR: "\x1b[38;5;238m"})
		for x := cols / 2; x < cols && x-cols/2 < len(line); x++ {
			f.Set(x, y, screen.Cell{Ch: line[x-cols/2 : x-cols/2+1]})
		}
	}
	f.Text(0, rows-1, " live  1 bash  2 vim  3 backend-services ", "\x1b[38;5;245m")
	return f
}

// counter counts the bytes written to it.
type counter struct{ n int }

func (c *counter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }

// benchCases are the frames and previous frames: a full draw, the same frame,
// and one changed cell.
func benchCases(cols, rows int) (f *screen.Frame, prevs map[string]*screen.Frame) {
	f = benchFrame(cols, rows)
	same := screen.NewFrame(cols, rows)
	copy(same.Cells, f.Cells)
	one := screen.NewFrame(cols, rows)
	copy(one.Cells, f.Cells)
	one.Cells[5*cols+3].Ch = "X"
	return f, map[string]*screen.Frame{"full": nil, "same": same, "one-cell": one}
}

// Flush into a writer that counts the bytes: out-B is what the terminal
// gets, B/op what Flush allocates for it.
func BenchmarkFlush(b *testing.B) {
	for _, size := range [][2]int{{120, 40}, {240, 70}} {
		f, prevs := benchCases(size[0], size[1])
		for _, name := range []string{"full", "same", "one-cell"} {
			b.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], name), func(b *testing.B) {
				c := &counter{}
				b.ReportAllocs()
				for range b.N {
					f.Flush(c, prevs[name])
				}
				b.ReportMetric(float64(c.n)/float64(b.N), "out-B/op")
			})
		}
	}
}

// AppendFlush into a buffer that the caller reuses, warmed by one frame.
func BenchmarkAppendFlush(b *testing.B) {
	for _, size := range [][2]int{{120, 40}, {240, 70}} {
		f, prevs := benchCases(size[0], size[1])
		for _, name := range []string{"full", "same", "one-cell"} {
			b.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], name), func(b *testing.B) {
				buf := f.AppendFlush(nil, prevs[name])
				b.ReportAllocs()
				out := 0
				for range b.N {
					buf = f.AppendFlush(buf[:0], prevs[name])
					out += len(buf)
				}
				b.ReportMetric(float64(out)/float64(b.N), "out-B/op")
			})
		}
	}
}

// A full draw of 240×70, then 20 frames of one changed cell, as after a
// window switch: with Flush, and with one reused buffer, which keeps the size
// of the full draw.
func BenchmarkLargeThenSmall(b *testing.B) {
	big, prevs := benchCases(240, 70)
	small := prevs["one-cell"]
	b.Run("Flush", func(b *testing.B) {
		c := &counter{}
		b.ReportAllocs()
		for range b.N {
			big.Flush(c, nil)
			for range 20 {
				big.Flush(c, small)
			}
		}
		b.ReportMetric(float64(c.n)/float64(b.N), "out-B/op")
	})
	b.Run("AppendFlush", func(b *testing.B) {
		var buf []byte
		b.ReportAllocs()
		out := 0
		for range b.N {
			buf = big.AppendFlush(buf[:0], nil)
			out += len(buf)
			for range 20 {
				buf = big.AppendFlush(buf[:0], small)
				out += len(buf)
			}
		}
		b.ReportMetric(float64(out)/float64(b.N), "out-B/op")
	})
}

// A full draw of 240×70 between BeginSync and EndSync, written in one call:
// with Flush into a strings.Builder, as trex does it, and with AppendFlush
// into a reused buffer.
func BenchmarkSyncedFrame(b *testing.B) {
	f := benchFrame(240, 70)
	b.Run("Flush", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			var sb strings.Builder
			sb.WriteString("\x1b[?2026h")
			f.Flush(&sb, nil)
			sb.WriteString("\x1b[?2026l")
			io.WriteString(io.Discard, sb.String())
		}
	})
	b.Run("AppendFlush", func(b *testing.B) {
		var buf []byte
		b.ReportAllocs()
		for range b.N {
			buf = append(buf[:0], "\x1b[?2026h"...)
			buf = f.AppendFlush(buf, nil)
			buf = append(buf, "\x1b[?2026l"...)
			io.Discard.Write(buf)
		}
	})
}
