// Package tide is a minimal async terminal toolkit for fullscreen TUI apps.
// The code is in the packages below it:
//
//   - term controls the host terminal: raw mode, mouse, size, cursor, style
//   - input decodes key, mouse and paste events
//   - screen has Frame, a grid of cells, and Viewport, a scroll window
//   - widget has Field, Picker, Prompt, Confirm and Spinner
//   - text measures and wraps text in terminal cells
//
// tide is not a framework, not a line editor, and has no app scaffold.
package tide
