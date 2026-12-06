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
)

// Event is one decoded unit of terminal input.
type Event struct {
	Kind  EventKind
	Key   Key
	Paste string
	Mouse Mouse
}
