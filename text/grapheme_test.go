package text

import (
	"slices"
	"testing"
)

func TestGrapheme(t *testing.T) {
	for _, c := range []struct {
		ch    string
		width int
	}{
		{"a", 1},
		{"漢", 2},
		{"é̂", 1},
		{"👨‍👩‍👧", 2},
		{"👍🏽", 2},
		{"👩🏽‍🚀", 2},
		{"☝🏽", 2},
		{"🏳️‍🌈", 2},
		{"🤷‍♂️", 2},
		{"❤️", 2},
		{"▶️", 2},
		{"1️⃣", 2},
		{"\U0001f1ee\U0001f1f9", 2},
		{"🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f", 2},
		{"a️", 1},
		{"ی‌", 1}, // Persian, with a non-joiner
		{"\n", 0},
	} {
		// Each character ends before a letter and before the same character.
		for _, rest := range []string{"", "x", c.ch} {
			if ch, w := Grapheme(c.ch + rest); ch != c.ch || w != c.width {
				t.Errorf("Grapheme(%+q) = %+q, %d, want %+q, %d", c.ch+rest, ch, w, c.ch, c.width)
			}
		}
		if w := DisplayWidth("x" + c.ch + "x"); w != c.width+2 {
			t.Errorf("width of x%+qx is %d, want %d", c.ch, w, c.width+2)
		}
	}
	if ch, w := Grapheme(""); ch != "" || w != 0 {
		t.Errorf("empty text: %q, %d", ch, w)
	}
}

func TestClipAndWrapCutNoCharacter(t *testing.T) {
	const family = "👨‍👩‍👧"
	for width, want := range []string{"", "a", "a", "a" + family, "a" + family + "é", "a" + family + "é"} {
		if got := Clip("a"+family+"é", width); got != want {
			t.Errorf("width %d: %+q, want %+q", width, got, want)
		}
	}
	got := Wrap(family+family+"abcé"+"d", 4)
	if want := []string{family + family, "abcé", "d"}; !slices.Equal(got, want) {
		t.Errorf("got %+q, want %+q", got, want)
	}
}
