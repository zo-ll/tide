package widget

import "testing"

var braille = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func TestSpinnerCyclesAndWraps(t *testing.T) {
	s := NewSpinner(braille...)
	for i, want := range braille {
		if got := s.Tick(); got != want {
			t.Fatalf("tick %d = %q, want %q", i, got, want)
		}
	}
	// After a full cycle it wraps to the first frame again.
	if got := s.Tick(); got != braille[0] {
		t.Fatalf("wrap tick = %q, want %q", got, braille[0])
	}
}

// tide has no frames of its own, and the program may change them.
func TestSpinnerTakesTheFramesOfTheProgram(t *testing.T) {
	s := NewSpinner()
	if got := s.Tick(); got != "" {
		t.Fatalf("no frames: tick = %q", got)
	}
	s = NewSpinner("a", "b", "c")
	s.Tick()
	s.Tick()
	s.Frames = []string{"x"}
	if got := s.Tick(); got != "x" {
		t.Fatalf("after fewer frames: tick = %q", got)
	}
}
