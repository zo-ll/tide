package term

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// The race detector finds a Size that reads the cache while WatchResize
// writes it.
func TestSizeWhileWatchResizeRuns(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	term, err := Open(r, w)
	if err != nil {
		t.Fatal(err)
	}
	want := term.Size()
	redrawn := make(chan Size, 1)
	defer term.WatchResize(func() { redrawn <- term.Size() })()
	for range 20 {
		if err := syscall.Kill(os.Getpid(), syscall.SIGWINCH); err != nil {
			t.Fatal(err)
		}
		timeout := time.After(5 * time.Second)
		for done := false; !done; {
			select {
			case got := <-redrawn:
				if got != want {
					t.Fatalf("size in redraw %v, want %v", got, want)
				}
				done = true
			case <-timeout:
				t.Fatal("no redraw after SIGWINCH")
			default:
				if got := term.Size(); got != want {
					t.Fatalf("size %v, want %v", got, want)
				}
			}
		}
	}
}
