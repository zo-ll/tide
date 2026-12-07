package term

import (
	"io"
	"os"
)

// Fullscreen selects the modes that OpenFullscreen turns on, in addition to
// raw mode and the alternate screen.
type Fullscreen struct {
	Mouse        bool // EnableMouse
	MouseDrag    bool // EnableMouseDrag, which includes Mouse
	AltScroll    bool // EnableAltScroll; not used with Mouse or MouseDrag
	KittyKeys    int  // the flags for EnableKittyKeys, or 0
	ThemeReports bool // EnableThemeReports
	FocusReports bool // EnableFocusReports
}

// OpenFullscreen opens the terminal for a fullscreen app: raw mode, the
// alternate screen and the modes of o. If a step fails, it undoes the earlier
// steps and returns the error. Close restores the terminal.
func OpenFullscreen(in *os.File, out io.Writer, o Fullscreen) (*Terminal, error) {
	t, err := Open(in, out)
	if err != nil {
		return nil, err
	}
	if err := t.enter(o); err != nil {
		_ = t.Close()
		return nil, err
	}
	return t, nil
}

func (t *Terminal) enter(o Fullscreen) error {
	// The alternate screen has its own kitty flags, so it comes before them.
	steps := []func() error{t.EnterRaw, t.EnterAltScreen}
	switch {
	case o.MouseDrag:
		steps = append(steps, t.EnableMouseDrag)
	case o.Mouse:
		steps = append(steps, t.EnableMouse)
	case o.AltScroll:
		steps = append(steps, t.EnableAltScroll)
	}
	if o.KittyKeys != 0 {
		steps = append(steps, func() error { return t.EnableKittyKeys(o.KittyKeys) })
	}
	if o.ThemeReports {
		steps = append(steps, t.EnableThemeReports)
	}
	if o.FocusReports {
		steps = append(steps, t.EnableFocusReports)
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
