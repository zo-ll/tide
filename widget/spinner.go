package widget

// Spinner is a frame-state animator for indeterminate progress. It owns no
// goroutine, timer, or interval: the caller drives it by calling Tick() each
// render and writing the returned frame wherever it likes (e.g. via
// WriteClipped at a fixed row/col). This keeps animation tied to the app's own
// event loop rather than a background ticker.
//
// tide has no frames of its own: the program gives them, such as the braille
// cycle "⠋", "⠙", "⠹", ... With no frames, Tick returns "".
type Spinner struct {
	Frames []string
	pos    int
}

// NewSpinner returns a spinner with the given frames, positioned at the first.
func NewSpinner(frames ...string) *Spinner { return &Spinner{Frames: frames} }

// Tick returns the current frame and advances to the next, wrapping around
// at the end of the cycle.
func (s *Spinner) Tick() string {
	if len(s.Frames) == 0 {
		return ""
	}
	s.pos %= len(s.Frames) // the program may have changed the frames
	frame := s.Frames[s.pos]
	s.pos = (s.pos + 1) % len(s.Frames)
	return frame
}
