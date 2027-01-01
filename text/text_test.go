package text

import (
	"slices"
	"testing"
)

func TestWrapPrefersWordBoundary(t *testing.T) {
	lines := Wrap("hello world", 8)
	if len(lines) != 2 || lines[0] != "hello" || lines[1] != "world" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestWrapAtSpaceAfterFullLine(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		want  []string
	}{
		{"abcd efgh", 4, []string{"abcd", "efgh"}},
		{"ab cd ef", 5, []string{"ab cd", "ef"}},
		{"界界   ab", 4, []string{"界界", "ab"}},
	} {
		if got := Wrap(tc.text, tc.width); !slices.Equal(got, tc.want) {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestWrapHardWrapsLongWord(t *testing.T) {
	lines := Wrap("superlong", 5)
	if len(lines) != 2 || lines[0] != "super" || lines[1] != "long" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestDisplayWidthHandlesWideRunes(t *testing.T) {
	if w := DisplayWidth("界界界"); w != 6 {
		t.Fatalf("width = %d, want 6", w)
	}
	if w := DisplayWidth("ab"); w != 2 {
		t.Fatalf("width = %d, want 2", w)
	}
	if w := DisplayWidth(""); w != 0 {
		t.Fatalf("width = %d, want 0", w)
	}
}

func TestWrapPlainSplitsParagraphs(t *testing.T) {
	out := WrapPlain("hello\nworld", 80)
	if len(out) != 2 || out[0] != "hello" || out[1] != "world" {
		t.Fatalf("out = %#v", out)
	}
}

func TestRuneWidth(t *testing.T) {
	for _, c := range []struct {
		name  string
		runes []rune
		want  int
	}{
		{"wide", []rune{'✅', '⚡', '❌', '⭐', 0x17000 /* Tangut */, '漢', '한', 'Ａ', '😀', '🚀', 0x1fae9 /* Unicode 16 */}, 2},
		{"not wide", []rune{'a', 'è', '─', '✓', '❤', '☰' /* wide since Unicode 16 */, 0x1f321, 0x1f5a5, 0x1f800, 0x1f1ee, 'ｱ'}, 1},
		{"marks", []rune{0x0301, 0x05b0 /* Hebrew */, 0x064b /* Arabic */, 0x0941 /* Devanagari */, 0x20dd, 0x3099}, 0},
		{"zero width", []rune{0x200b, 0x200c, 0x200d, 0xfe0f}, 0},
		{"control", []rune{0, '\n', 0x1b, 0x7f, 0x9b}, 0},
	} {
		for _, r := range c.runes {
			if got := RuneWidth(r); got != c.want {
				t.Errorf("%s: width of %U is %d, want %d", c.name, r, got, c.want)
			}
			if got, want := IsCombining(r), c.want == 0 && c.name != "control"; got != want {
				t.Errorf("%s: IsCombining(%U) = %v, want %v", c.name, r, got, want)
			}
		}
	}
}

func TestWrapKeepsMarksWithTheirLetter(t *testing.T) {
	lines := Wrap("✅abש\u05b8לו", 5)
	if len(lines) != 2 || lines[0] != "✅abש\u05b8" || lines[1] != "לו" {
		t.Fatalf("lines = %+q", lines)
	}
}
