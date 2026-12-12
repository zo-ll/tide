// Package input reads terminal input and decodes it into key, mouse and
// paste events.
package input

import (
	"io"
	"os"
	"sync"
	"sync/atomic"
)

// Input reads bytes from a terminal file in a goroutine and delivers them over
// a channel: callers that need to select on input alongside other event
// sources (an async TUI loop, approval channels, model events) consume
// Input.Next() instead of blocking on a file read.
type Input struct {
	file *os.File
	ch   chan byte
	err  error
	once sync.Once

	// Events switches the pump to whole reads. Any bytes already sent
	// on ch must reach the decoder before the first whole read.
	chunked atomic.Bool
	reads   chan []byte
	start   sync.Once
	events  <-chan Event
}

const chunkSize = 4096

// NewInput starts a goroutine that copies bytes from f into an internal
// channel. Next returns the next byte, or an error once the read fails.
func NewInput(f *os.File) *Input {
	in := &Input{file: f, ch: make(chan byte, 128), reads: make(chan []byte)}
	go in.pump()
	return in
}

func (in *Input) pump() {
	defer close(in.reads)
	var buf [256]byte
	for !in.chunked.Load() {
		n, err := in.file.Read(buf[:])
		for _, b := range buf[:n] {
			in.ch <- b
		}
		if err != nil {
			in.err = err
			close(in.ch)
			return
		}
	}
	close(in.ch)

	// The decoder asks for a read only after consuming the previous one.
	// With an unbuffered channel, sending b makes it safe to reuse a.
	var a, b [chunkSize]byte
	current, spare := a[:], b[:]
	for {
		n, err := in.file.Read(current)
		if n > 0 {
			in.reads <- current[:n]
			current, spare = spare, current
		}
		if err != nil {
			in.err = err
			return
		}
	}
}

// Next returns the next byte. Once the underlying read fails, Next returns
// (0, err) on every subsequent call.
func (in *Input) Next() (byte, error) {
	b, ok := <-in.ch
	if !ok {
		return 0, io.EOF
	}
	return b, nil
}

// C returns the channel that Next reads from, for callers that select on
// input together with other channels or need a timeout. It closes when the
// read fails. Use C, Next or Events on one Input, not more than one.
func (in *Input) C() <-chan byte { return in.ch }

// Err returns the last read error, if any.
func (in *Input) Err() error { return in.err }

// Stop signals the pump goroutine to exit by closing the file's read side.
// It is safe to call multiple times.
func (in *Input) Stop() {
	in.once.Do(func() { _ = in.file.Close() })
}

// Events decodes this Input's bytes. Use C, Next or Events on one Input,
// not more than one. Repeated calls to Events return the same channel.
func (in *Input) Events() <-chan Event {
	in.start.Do(func() {
		in.chunked.Store(true)
		in.events = decode(in.ch, in.reads)
	})
	return in.events
}
