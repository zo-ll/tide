package input

// Mouse is one SGR mouse report.
type Mouse struct {
	// Button is 0 left, 1 middle, 2 right, or 8 to 11 for the extra
	// buttons (such as back and forward). Motion with no button held is 3.
	Button int
	X, Y   int // 0-based cell
	Press  bool
	Motion bool
	Wheel  int // vertical wheel: -1 up, +1 down; 0 for anything else
	WheelX int // horizontal wheel: -1 left, +1 right; 0 for anything else
	Mods   Mods
}

// EventKind says which field of an Event is set.
type EventKind int

const (
	EventKey EventKind = iota
	EventPaste
	EventMouse
	EventColor // the answer to a question of term.QueryColors
	EventTheme // the terminal changed its colors (term.EnableThemeReports)
	EventFocus // the terminal got or lost the focus (term.EnableFocusReports)
	EventName  // the answer to term.QueryName
)

// Event is one decoded unit of terminal input.
type Event struct {
	Kind  EventKind
	Key   Key
	Paste string
	Mouse Mouse
	Color Color
	// Focused tells, for EventFocus, whether the terminal has the focus now.
	Focused bool
	// Name is, for EventName, what the terminal calls itself, often with its
	// version, such as "foot(1.25.0)".
	Name string
}

// Color is a color that the terminal uses. Index is 0 to 255 for the palette,
// or one of the constants below.
type Color struct {
	Index   int
	R, G, B uint8
}

const (
	ColorForeground = 256 + iota // the default text color
	ColorBackground
	ColorCursor
)
