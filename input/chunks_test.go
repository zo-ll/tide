package input

import (
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// pasteInputs are inputs about bracketed paste: the markers, near matches of
// them in the text, UTF-8, newlines, pastes one after another, keys after a
// paste in the same read, and pastes that the end cuts off.
var pasteInputs = map[string]string{
	"paste":                "\x1b[200~hello\x1b[201~",
	"empty":                "\x1b[200~\x1b[201~",
	"near ends":            "\x1b[200~a\x1b[201b\x1b[20\x1b[2011~\x1b\x1b[201~",
	"near start":           "\x1b[20~\x1b[2000~x\x1b[200~y\x1b[201~",
	"utf8":                 "é\x1b[200~é漢😀\x1b[201~漢",
	"newlines":             "\x1b[200~a\r\nb\nc\r\x1b[201~\r",
	"escapes inside":       "\x1b[200~\x1b[A\x1b]11;rgb:1/2/3\x07\x1b[<0;1;1M\x1b[201~",
	"adjacent":             "\x1b[200~one\x1b[201~\x1b[200~two\x1b[201~",
	"key after":            "\x1b[200~p\x1b[201~x",
	"sequence after":       "\x1b[200~p\x1b[201~\x1b[A\x1b[1;5D",
	"keys around":          "ab\x1b[200~p\x1b[201~cd",
	"cut off":              "\x1b[200~unfinished",
	"cut off in the end":   "\x1b[200~unfinished\x1b[20",
	"cut off in the start": "x\x1b[20",
	"tilde and NUL":        "\x1b[200~~~\x00\x1b[201~~",
	"pushback":             "\x1b]\x1b[200~one\x1b[201~\x1b[\x1b[200~two\x1b[201~",
	"long":                 "\x1b[200~" + strings.Repeat("0123456789", 1000) + "\x1b[201~z",
}

// decodeChunked decodes b, sent as whole reads cut at the offsets in cuts,
// as an Input sends them after Events.
func decodeChunked(b string, cuts []int) []Event {
	reads := make(chan []byte)
	evs := decode(nil, reads)
	go func() {
		from := 0
		for _, to := range append(slices.Clone(cuts), len(b)) {
			for from < to {
				n := min(to-from, chunkSize)
				reads <- []byte(b[from : from+n])
				from += n
			}
		}
		close(reads)
	}()
	var got []Event
	for ev := range evs {
		got = append(got, ev)
	}
	return got
}

// The events from whole reads are the events from single bytes, wherever
// the reads cut the input: at each marker byte, at each pair of offsets
// of a short input, and at random offsets.
func TestChunksSameEventsAsBytes(t *testing.T) {
	old := EscTimeout
	EscTimeout = 500 * time.Millisecond // longer than any pause, also on a slow machine
	defer func() { EscTimeout = old }()
	rng := rand.New(rand.NewPCG(4, 0))
	for name, in := range pasteInputs {
		want := decodeAll(t, in)
		check := func(cuts []int) {
			t.Helper()
			if got := decodeChunked(in, cuts); !slices.Equal(got, want) {
				t.Fatalf("%s, cut at %v: got %v, want %v", name, cuts, keyStrings(got), keyStrings(want))
			}
		}
		check(nil)
		for i := 1; i < len(in); i++ {
			if i <= 16 || len(in)-i <= 16 || i%chunkSize == 0 {
				check([]int{i})
			}
		}
		if len(in) <= 64 {
			for i := 1; i < len(in); i++ {
				for j := i + 1; j < len(in); j++ {
					check([]int{i, j})
				}
			}
		}
		for range 20 {
			var cuts []int
			for at := rng.IntN(12) + 1; at < len(in); at += rng.IntN(12) + 1 {
				cuts = append(cuts, at)
			}
			check(cuts)
		}
	}
}

// A split can fall inside either marker. Check the actual paste strings,
// not just agreement with the byte decoder, which shares the parser.
func TestPasteBoundaries(t *testing.T) {
	const start, end = "\x1b[200~", "\x1b[201~"
	body := strings.Repeat("a~\x00漢\x1b[201!", 800) + "tail"
	data := start + body + end + start + "b" + end + "k"
	want := []Event{
		{Kind: EventPaste, Paste: body},
		{Kind: EventPaste, Paste: "b"},
		{Kind: EventKey, Key: Key{Rune: 'k'}},
	}
	for i := 1; i < len(start); i++ {
		for j := 1; j < len(end); j++ {
			cuts := []int{i, len(start) + len(body) + j}
			if got := decodeChunked(data, cuts); !slices.Equal(got, want) {
				t.Fatalf("marker splits at %d and %d: got %d events, want two intact pastes and k", i, j, len(got))
			}
		}
	}
}

// The events through a real pipe are the events of Decode, when the input
// comes in one write or in two.
func TestEventsThroughAPipe(t *testing.T) {
	old := EscTimeout
	EscTimeout = 500 * time.Millisecond
	defer func() { EscTimeout = old }()
	for name, in := range pasteInputs {
		want := decodeAll(t, in)
		for _, cut := range []int{len(in), len(in) / 2, 3} {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			input := NewInput(r)
			evs := input.Events()
			if input.Events() != evs {
				t.Fatal("Events started a second decoder")
			}
			for _, part := range []string{in[:cut], in[cut:]} {
				if _, err := w.WriteString(part); err != nil {
					t.Fatal(err)
				}
			}
			w.Close()
			var got []Event
			for ev := range evs {
				got = append(got, ev)
			}
			input.Stop()
			if !slices.Equal(got, want) {
				t.Errorf("%s, written at %d: got %v, want %v", name, cut, keyStrings(got), keyStrings(want))
			}
			if input.Err() != io.EOF {
				t.Errorf("%s: Err %v after the end", name, input.Err())
			}
		}
	}
}

// The pump may already have read part of a sequence before Events takes
// over. Check every split, including EOF before the switch.
func TestEventsAfterBytes(t *testing.T) {
	const data = "a\x1b[200~b漢\x1b[201~\x1b[A"
	want := decodeAll(t, data)
	for i := 0; i <= len(data); i++ {
		src := make(chan byte, i)
		for j := range i {
			src <- data[j]
		}
		close(src)
		reads := make(chan []byte, 1)
		if i < len(data) {
			reads <- []byte(data[i:])
		}
		close(reads)
		var got []Event
		for ev := range decode(src, reads) {
			got = append(got, ev)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("after %d bytes: got %v, want %v", i, got, want)
		}
	}
}

// Stop during a paste ends it with what came, as the end of the input does,
// and closes the events.
func TestEventsStopInAPaste(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	input := NewInput(r)
	evs := input.Events()
	if _, err := w.Write([]byte("k\x1b[200~part")); err != nil {
		t.Fatal(err)
	}
	if ev := <-evs; ev.Kind != EventKey || ev.Key.Rune != 'k' {
		t.Fatalf("event %v", ev)
	}
	input.Stop()
	input.Stop()
	var got []Event
	timeout := time.After(5 * time.Second)
	for done := false; !done; {
		select {
		case ev, ok := <-evs:
			if !ok {
				done = true
				break
			}
			got = append(got, ev)
		case <-timeout:
			t.Fatal("the events did not close after Stop")
		}
	}
	if len(got) != 1 || got[0].Kind != EventPaste || got[0].Paste != "part" {
		t.Errorf("after Stop: %v", keyStrings(got))
	}
}

func TestInputByteReaders(t *testing.T) {
	const data = "ab\x00\x1b[200~é\x1b[201~"
	for _, useChannel := range []bool{false, true} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		in := NewInput(r)
		defer in.Stop()
		if _, err := w.WriteString(data); err != nil {
			t.Fatal(err)
		}
		w.Close()
		var got []byte
		if useChannel {
			for b := range in.C() {
				got = append(got, b)
			}
		} else {
			for range len(data) {
				b, err := in.Next()
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, b)
			}
			for range 2 {
				if b, err := in.Next(); b != 0 || err != io.EOF {
					t.Fatalf("Next at EOF: %d, %v", b, err)
				}
			}
		}
		if string(got) != data || in.Err() != io.EOF {
			t.Errorf("C=%v: got %q, err %v", useChannel, got, in.Err())
		}
	}
}

// After a paste of 1 MiB the decoder keeps no buffer of its size: the heap
// comes back after the event goes.
func TestPasteKeepsNoBuffer(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	input := NewInput(r)
	evs := input.Events()
	defer func() {
		w.Close()
		input.Stop()
		for range evs {
		}
	}()
	heap := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := heap()
	if _, err := w.WriteString("\x1b[200~" + strings.Repeat("x", 1<<20) + "\x1b[201~k"); err != nil {
		t.Fatal(err)
	}
	if ev := <-evs; ev.Kind != EventPaste || len(ev.Paste) != 1<<20 {
		t.Fatalf("event %v", ev.Kind)
	}
	if ev := <-evs; ev.Kind != EventKey || ev.Key.Rune != 'k' {
		t.Fatalf("event %v", ev)
	}
	if after := heap(); after > before+256<<10 {
		t.Errorf("the heap grew by %d bytes after the paste", after-before)
	}
}
