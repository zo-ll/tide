# tide

Minimal async terminal toolkit for Go fullscreen TUI apps.

Tide is the layer *below* a TUI framework: frame painting at absolute row/col,
channel-based input you select on, escape/mouse parsing, modal widgets, and a
scroll viewport. No reactive model, no component tree, no app scaffold — you
build your own event loop and call tide to paint and read. Standard library
only.

It exists for apps that want a fullscreen terminal UI without adopting a full
framework. Application state, transcripts, tool dispatch, and domain rendering
belong in the app; tide stays the small terminal surface underneath.

## Packages

| Package | What it has |
| --- | --- |
| [`term`](term) | `Terminal`: raw mode, alternate screen, mouse and kitty keyboard reports, cached size (`WatchResize`); cursor, clipboard, color, style and program status (OSC 7501) sequences |
| [`input`](input) | `Input`: an async byte reader; `Events` and `Decode`: `Key`, `Mouse`, paste and `Color` events |
| [`screen`](screen) | `Frame`: a cell grid that writes only changed rows; `Viewport`: a scroll window; direct draw helpers |
| [`widget`](widget) | `Field`, `Picker`, `Prompt`, `Confirm` and `Spinner` |
| [`text`](text) | `DisplayWidth`, `Wrap`, `WrapPlain`, `Clip` and `Grapheme` |

`text` and `input` import no other tide package. `term` does not either.
`screen` uses `term` and `text`, and `widget` uses `input`, `screen` and
`text`.

## Details

- **Terminal** — `OpenFullscreen` opens the terminal for a fullscreen app, and
  `Close` restores it, with the cursor. Or control each step: raw mode, alternate screen, SGR mouse enable/disable, kitty
  keyboard protocol (`EnableKittyKeys`, popped again by `Close`), cached
  size refreshed on `SIGWINCH` via `WatchResize`, cursor + style helpers
  (`HideCursor`/`ShowCursor`/`MoveTo`/`ClearLine`/`SetClipboard`).
  Terminal control uses direct `syscall` ioctls on Linux and an `stty`
  fallback elsewhere (build-tagged, no external deps)
- **Style helpers** — synchronized (tear-free) output with `BeginSync`/`EndSync`,
  8-color `SetFg`/`SetBg`/`ResetAttr`, and OSC-8 `Hyperlink` for clickable links
- **Input** — goroutine + channel byte reader for async loops that select on
  input alongside other event sources (the channel-friendly counterpart to a
  blocking `f.Read`). `C()` exposes the channel.
- **Events** / **Decode** — key decoder: `Key` (named keys, text runes,
  `Mods`), `Mouse` (SGR, wheel, drag), and bracketed `Paste`. Reads legacy,
  xterm-modifier and kitty CSI u encodings, and tells a lone Escape from a
  sequence with a short timeout (`EscTimeout`)
- **ReadEscape** / **EscapeKind** — deprecated. Use `Input.Events` or
  `Decode`. `ReadEscape` blocks after a lone Escape until the next key
  arrives, and it does not decode most keys
- **Frame** — a full-screen cell grid (`Set`, `Fill`, `Box` with the glyphs
  that you give, width-aware `Text`) whose
  `Flush` writes only the rows that changed since the previous frame, then
  places the cursor as `Frame.Cursor` says (position and shape);
  `AppendFlush` appends the same bytes to a buffer that you keep
- **Draw helpers** — `WriteClipped` (move + clear-line + display-width-clipped
  write), `DrawBox` (titled bordered modal frame, with your glyphs), `WrapPlain` (paragraph-aware
  wrap), `HeaderLine` (two-column status/help row)
- **Widgets** — `Picker` (searchable scrollable list; `Match` lets your program
  decide which items show for the typed text, and in which order), `Prompt` (one-line
  text input) and `Confirm` (yes/no question): modals that take keys from
  your event loop (`Key`) and draw over your frame (`Draw`); a `Picker` also
  takes clicks and the wheel (`Mouse`); `Field`, the text
  input of `Prompt` at any position in your own layout; and `Spinner`
  (caller-driven progress indicator, with your frames)
- **Viewport** — scrollback window with `Scroll` / `Bottom` / `Visible`
- **Text engine** — `DisplayWidth`, `Wrap`, `Clip` and `Grapheme`, which take
  combining marks, East-Asian wide/fullwidth runes and emoji sequences as the
  characters that the user sees

## Install

```
go get github.com/zo-ll/tide@latest
```

## Usage sketch

```go
t, err := term.OpenFullscreen(os.Stdin, os.Stdout, term.Fullscreen{
    Mouse:     true,
    KittyKeys: term.KittyDisambiguate,
})
if err != nil {
    return err
}
defer t.Close()

resize := make(chan struct{}, 1)
defer t.WatchResize(func() {
    select {
    case resize <- struct{}{}:
    default: // a redraw already waits
    }
})()

events := input.NewInput(t.In).Events()
var prev *screen.Frame
for {
    select {
    case <-resize:
        prev = nil // full redraw
    case ev := <-events:
        // ev.Kind is EventKey, EventPaste or EventMouse
    }
    size := t.Size()
    f := screen.NewFrame(size.Cols, size.Rows)
    f.Text(0, 0, "hello", "\x1b[1m")
    f.Cursor = screen.Cursor{Visible: true, X: 5, Y: 0, Shape: screen.CursorBar}
    term.BeginSync(t.Out)
    f.Flush(t.Out, prev)
    term.EndSync(t.Out)
    prev = f
}

// modal: keep it while it is open
picker := &widget.Picker{Title: "choose", Items: items, Style: style} // see below
// on each key event:
if done, ok := picker.Key(ev.Key); done {
    if ok {
        use(picker.Choice())
    }
    picker = nil
}
// when drawing, after your own content:
picker.Draw(f)
```

A `Picker` can take other answers than one item. With a `Ticked` map, the user
chooses several: Tab or a click ticks an item, and Enter confirms. With `Other`,
the last line offers the typed text, and `Typed` returns it:

```go
files := &widget.Picker{Title: "stage", Items: items, Style: style,
    Ticked: map[string]bool{"a.go": true}, TickedMarker: "[x] ", UntickedMarker: "[ ] "}
// after Key reports done and ok: files.Ticked holds the ticked items
fruit := &widget.Picker{Title: "fruit", Items: items, Other: true, Style: style}
// after Key reports done and ok:
if text, ok := fruit.Typed(); ok {
    use(text)
} else {
    use(fruit.Choice())
}
```

`Paste` adds pasted text to the filter.

To make no new memory for each frame, keep one buffer, append the frame to
it with `AppendFlush`, and write it in one call. The bytes are those of
`Flush`. You own the buffer; tide keeps no reference to it. After a frame that
changed much, you can drop a large buffer, so that it does not keep the memory:

```go
var buf []byte // kept between frames
// ...
buf = append(buf[:0], "\x1b[?2026h"...) // as term.BeginSync
buf = f.AppendFlush(buf, prev)
buf = append(buf, "\x1b[?2026l"...) // as term.EndSync
_, err := t.Out.Write(buf)
if cap(buf) > 256<<10 {
    buf = nil
}
```

`AppendFlush` comes with the first release after v0.3.5. A program that pins
tide in its `go.mod` gets it when it moves its `require` line to that release;
`Flush` works as before, so the move needs no other change.

## No look of its own

tide gives the parts, and your program gives the look. tide holds no color,
attribute, box glyph or spinner frame, and has no default style: a field that
you leave empty draws nothing extra. A modal widget takes a `widget.Style`:

```go
style := widget.Style{
    Border: screen.BoxGlyphs{
        Horizontal: "─", Vertical: "│",
        TopLeft: "╭", TopRight: "╮", BottomLeft: "╰", BottomRight: "╯",
        LeftJoin: "├", RightJoin: "┤", // for the line across a DrawBox
    },
    BorderSGR:      "\x1b[38;5;240m",
    Marker:         "  ",
    SelectedMarker: "> ",
    SelectedSGR:    "\x1b[7m",
}
picker := &widget.Picker{Title: "choose", Items: items, Style: style}
spinner := widget.NewSpinner("⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏")
```

You can change `Style` or `Frames` at any time; the next draw uses them.

## Key inspector

`tidekeys` shows the bytes that your terminal sends for each key, mouse action,
paste and focus change, and the event that tide makes of them. It can switch the
kitty keyboard protocol on and off. [Its source](cmd/tidekeys/main.go) is also a
short example of a tide app.

```
go run github.com/zo-ll/tide/cmd/tidekeys@latest
```

## Scope

tide is deliberately not:
- a reactive/component framework
- a line editor (the old blocking `Editor` was removed; async apps build their
  own input handling on `Input.Events`)
- an app scaffold — there is no `App.Run`; your loop owns control flow

## Status

Small, stable core. One real consumer: [`trex`](https://github.com/zo-ll/trex).
`Picker`/`Prompt`/`Confirm` are covered by scripted key tests.

## Contributing

Issues are welcome. Pull requests are not accepted.
See [CONTRIBUTING.md](.github/CONTRIBUTING.md).

## License

MIT
