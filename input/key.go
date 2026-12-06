package input

import "strings"

// Mods is a set of modifier keys.
type Mods uint8

const (
	ModShift Mods = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
)

// String joins the held modifiers with "+" in the order shift, ctrl, alt,
// super, such as "ctrl+alt". No modifiers is "".
func (m Mods) String() string {
	var p []string
	if m&ModShift != 0 {
		p = append(p, "shift")
	}
	if m&ModCtrl != 0 {
		p = append(p, "ctrl")
	}
	if m&ModAlt != 0 {
		p = append(p, "alt")
	}
	if m&ModSuper != 0 {
		p = append(p, "super")
	}
	return strings.Join(p, "+")
}

// modsFromParam decodes the xterm and kitty modifier parameter, 1 + bits.
func modsFromParam(v int) Mods {
	if v < 1 {
		return 0
	}
	b := v - 1
	var m Mods
	if b&1 != 0 {
		m |= ModShift
	}
	if b&2 != 0 {
		m |= ModAlt
	}
	if b&4 != 0 {
		m |= ModCtrl
	}
	if b&8 != 0 {
		m |= ModSuper
	}
	return m
}

// Key names for keys that type no text. A Key with an empty Name is a text
// key, and its Rune says which.
const (
	KeyEnter     = "enter"
	KeyTab       = "tab"
	KeyBackspace = "backspace"
	KeyEscape    = "escape"
	KeySpace     = "space"
	KeyUp        = "up"
	KeyDown      = "down"
	KeyLeft      = "left"
	KeyRight     = "right"
	KeyHome      = "home"
	KeyEnd       = "end"
	KeyInsert    = "insert"
	KeyDelete    = "delete"
	KeyPageUp    = "page-up"
	KeyPageDown  = "page-down"
	// Function keys are "f1" to "f12".
)

// Key is one key press.
//
// For a text key, Name is empty and Rune is the character, as the terminal
// sent it: shift+a is usually Rune 'A' with no ModShift, because legacy
// terminals fold shift into the character. With ctrl, Rune is the letter,
// such as 'c' for ctrl+c.
type Key struct {
	Name string
	Rune rune
	Mods Mods
}

// Text returns what the key types, or "" for a named key or a key held with
// ctrl, alt or super.
func (k Key) Text() string {
	if k.Mods&(ModCtrl|ModAlt|ModSuper) != 0 {
		return ""
	}
	if k.Name == KeySpace {
		return " "
	}
	if k.Name != "" {
		return ""
	}
	return string(k.Rune)
}

// String returns a readable form such as "ctrl+c", "alt+up" or "A".
func (k Key) String() string {
	name := k.Name
	if name == "" {
		name = string(k.Rune)
	}
	if m := k.Mods.String(); m != "" {
		return m + "+" + name
	}
	return name
}
