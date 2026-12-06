package screen

import "testing"

func TestViewportScrollAndClamp(t *testing.T) {
	v := &Viewport{Height: 3}
	v.SetLines([]string{"a", "b", "c", "d", "e"})
	if got := v.Visible(); len(got) != 3 || got[0] != "a" {
		t.Fatalf("visible = %#v", got)
	}
	v.Scroll(1)
	if got := v.Visible(); got[0] != "b" {
		t.Fatalf("after scroll visible = %#v", got)
	}
	v.Scroll(100) // clamp
	if got := v.Visible(); got[len(got)-1] != "e" {
		t.Fatalf("after over-scroll visible = %#v", got)
	}
	v.Scroll(-100) // clamp to top
	if got := v.Visible(); got[0] != "a" {
		t.Fatalf("after under-scroll visible = %#v", got)
	}
}

func TestViewportBottom(t *testing.T) {
	v := &Viewport{Height: 2}
	v.SetLines([]string{"a", "b", "c", "d"})
	v.Bottom()
	if got := v.Visible(); len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Fatalf("bottom visible = %#v", got)
	}
}
