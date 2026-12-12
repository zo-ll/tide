package screen_test

import (
	"bytes"
	"errors"
	"hash/fnv"
	"io"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zo-ll/tide/screen"
	"github.com/zo-ll/tide/text"
)

// flushBefore is Frame.Flush before AppendFlush, with only exported names:
// the reference of the tests below.
func flushBefore(f *screen.Frame, w io.Writer, prev *screen.Frame) error {
	rowEqual := func(y int) bool {
		if prev == nil || prev.Cols != f.Cols || prev.Rows != f.Rows {
			return false
		}
		return slices.Equal(f.Cells[y*f.Cols:(y+1)*f.Cols], prev.Cells[y*f.Cols:(y+1)*f.Cols])
	}
	writeLink := func(sb *strings.Builder, uri string) {
		for i := range len(uri) {
			if uri[i] < 0x20 || uri[i] > 0x7e {
				uri = ""
				break
			}
		}
		if uri == "" {
			sb.WriteString("\x1b]8;;\x1b\\")
			return
		}
		h := fnv.New64a()
		h.Write([]byte(uri))
		sb.WriteString("\x1b]8;id=" + strconv.FormatUint(h.Sum64(), 36) + ";" + uri + "\x1b\\")
	}
	var sb strings.Builder
	sb.WriteString("\x1b[?25l")
	for y := 0; y < f.Rows; y++ {
		if rowEqual(y) {
			continue
		}
		sb.WriteString("\x1b[" + strconv.Itoa(y+1) + ";1H\x1b[0m")
		cur, link := "", ""
		for x := 0; x < f.Cols; x++ {
			c := f.Cells[y*f.Cols+x]
			if c.Cont {
				continue
			}
			if c.SGR != cur {
				sb.WriteString("\x1b[0m" + c.SGR)
				cur = c.SGR
			}
			if c.Link != link {
				writeLink(&sb, c.Link)
				link = c.Link
			}
			cells := 1
			if next := f.At(x+1, y); next != nil && next.Cont {
				cells = 2
			}
			sum := 0
			for _, r := range c.Ch {
				sum += text.RuneWidth(r)
			}
			switch {
			case c.Ch == "":
				sb.WriteString("  "[:cells])
			case sum != cells:
				moveTo := func(x int) { sb.WriteString("\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(x+1) + "H") }
				sb.WriteString("  "[:cells])
				moveTo(x)
				if x+sum >= f.Cols {
					sb.WriteString("\x1b[?7l" + c.Ch + "\x1b[?7h")
				} else {
					sb.WriteString(c.Ch)
				}
				if x+cells < f.Cols {
					moveTo(x + cells)
				}
			default:
				sb.WriteString(c.Ch)
			}
		}
		if link != "" {
			writeLink(&sb, "")
		}
		sb.WriteString("\x1b[0m")
	}
	if c := f.Cursor; c.Visible && f.At(c.X, c.Y) != nil {
		sb.WriteString("\x1b[" + strconv.Itoa(c.Y+1) + ";" + strconv.Itoa(c.X+1) + "H")
		sb.WriteString("\x1b[" + strconv.Itoa(int(c.Shape)) + " q\x1b[?25h")
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// encodings returns what flushBefore, Flush, AppendFlush after a prefix, and
// AppendFlush into the reused buffer *buf give for f after prev.
func encodings(t *testing.T, f, prev *screen.Frame, buf *[]byte) (before, flush, appended, reused string) {
	t.Helper()
	var b1, b2 bytes.Buffer
	if err := flushBefore(f, &b1, prev); err != nil {
		t.Fatal(err)
	}
	if err := f.Flush(&b2, prev); err != nil {
		t.Fatal(err)
	}
	prefix := []byte("\x1b[?2026h")
	out := f.AppendFlush(prefix, prev)
	if !bytes.HasPrefix(out, []byte("\x1b[?2026h")) {
		t.Fatal("AppendFlush changed what was in dst")
	}
	*buf = f.AppendFlush((*buf)[:0], prev)
	return b1.String(), b2.String(), string(out[len("\x1b[?2026h"):]), string(*buf)
}

// The bytes are those of Flush before AppendFlush, for each kind of frame and
// previous frame: none, another size, the same, one cell changed, and random
// draws with styles, links, wide characters, marks and joined emoji, also at
// the right edge, and the cursor in each shape.
func TestAppendFlushAsBefore(t *testing.T) {
	var buf []byte
	check := func(name string, f, prev *screen.Frame) {
		t.Helper()
		before, flush, appended, reused := encodings(t, f, prev, &buf)
		if flush != before || appended != before || reused != before {
			t.Fatalf("%s:\nbefore   %q\nflush    %q\nappended %q\nreused   %q", name, before, flush, appended, reused)
		}
	}
	for seed := range int64(100) {
		r := rand.New(rand.NewSource(seed))
		cols, rows := 2+r.Intn(20), 1+r.Intn(6)
		var prev *screen.Frame
		for step := range 30 {
			f := screen.NewFrame(cols, rows)
			if prev != nil && r.Intn(4) > 0 {
				copy(f.Cells, prev.Cells)
			}
			for range r.Intn(4) {
				randomDraw(r, f)
			}
			check("random", f, prev)
			check("random, no previous frame", f, nil)
			check("random, another size", f, screen.NewFrame(cols+1, rows))
			same := screen.NewFrame(cols, rows)
			copy(same.Cells, f.Cells)
			check("random, the same", f, same)
			one := screen.NewFrame(cols, rows)
			copy(one.Cells, f.Cells)
			i := r.Intn(len(one.Cells))
			one.Cells[i].Ch += "x"
			check("random, one cell changed", f, one)
			_ = step
			prev = f
		}
	}
	// Characters of several runes in the last columns, and a link to the edge.
	for _, ch := range append(sequences, "漢", "e\u0301", "a\u200b") {
		for cols := 3; cols <= 6; cols++ {
			f := screen.NewFrame(cols, 1)
			f.Text(cols-2, 0, ch, "\x1b[1m")
			f.Set(0, 0, screen.Cell{Ch: "L", Link: "https://x.org/a"})
			f.Cursor = screen.Cursor{Visible: true, X: cols - 1, Shape: screen.CursorBar}
			check(strconv.Quote(ch)+" at the edge", f, nil)
		}
	}
	check("empty frame", screen.NewFrame(0, 0), nil)
}

// A terminal that gets the frames from one reused buffer shows what a full
// redraw shows.
func TestAppendFlushReusedShowsTheFrame(t *testing.T) {
	var buf []byte
	for seed := range int64(30) {
		r := rand.New(rand.NewSource(seed))
		cols, rows := 4+r.Intn(12), 2+r.Intn(5)
		updated := newEmulator(t, cols, rows)
		var prev *screen.Frame
		for range 30 {
			f := screen.NewFrame(cols, rows)
			if prev != nil && r.Intn(5) > 0 {
				copy(f.Cells, prev.Cells)
			}
			for range 1 + r.Intn(3) {
				randomDraw(r, f)
			}
			buf = f.AppendFlush(buf[:0], prev)
			if _, err := updated.Write(buf); err != nil {
				t.Fatal(err)
			}
			prev = f
			full := show(t, f)
			if !slices.Equal(updated.cells, full.cells) || updated.visible != full.visible ||
				full.visible && (updated.x != full.x || updated.y != full.y || updated.shape != full.shape) {
				t.Fatalf("seed %d: after updates:\n%s\nafter a full redraw:\n%s", seed, updated.text(), full.text())
			}
		}
	}
}

// writes counts the calls of Write and fails them with err.
type writes struct {
	n   int
	err error
}

func (w *writes) Write(p []byte) (int, error) {
	w.n++
	if w.err != nil {
		return 0, w.err
	}
	return len(p), nil
}

// Flush writes once, and returns the error of the writer.
func TestFlushWritesOnceAndReturnsTheError(t *testing.T) {
	f := screen.NewFrame(10, 3)
	f.Text(0, 0, "hello", "\x1b[1m")
	w := &writes{}
	if err := f.Flush(w, nil); err != nil || w.n != 1 {
		t.Errorf("%d writes, error %v", w.n, err)
	}
	full := errors.New("disk full")
	w = &writes{err: full}
	if err := f.Flush(w, nil); err != full || w.n != 1 {
		t.Errorf("%d writes, error %v, want %v", w.n, err, full)
	}
}

// A buffer that has the room takes the frame with no new memory, and the
// result uses its memory.
func TestAppendFlushReusesTheBuffer(t *testing.T) {
	f := screen.NewFrame(80, 24)
	for i := range f.Cells {
		f.Cells[i] = screen.Cell{Ch: string(rune('a' + i%26)), SGR: []string{"", "\x1b[1m"}[i/7%2], Link: []string{"", "https://x.org"}[i/50%2]}
	}
	f.Cursor = screen.Cursor{Visible: true, X: 3, Y: 4}
	buf := f.AppendFlush(nil, nil)
	if allocs := testing.AllocsPerRun(20, func() { buf = f.AppendFlush(buf[:0], nil) }); allocs != 0 && !raceEnabled {
		t.Errorf("%v allocations with a buffer that has the room", allocs)
	}
	out := f.AppendFlush(buf[:0], nil)
	if &out[0] != &buf[0] {
		t.Error("the result does not use the buffer")
	}
}
