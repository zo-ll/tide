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

## What it provides

- **Terminal** — raw mode, alternate screen, SGR mouse enable/disable, kitty
  keyboard protocol (`EnableKittyKeys`, popped again by `Close`), cached
  size refreshed on `SIGWINCH` via `WatchResize`, cursor + style helpers
  (`HideCursor`/`ShowCursor`/`MoveTo`/`ClearLine`/`SetClipboard`/`Dim`/`Warn`/`Command`).
  Terminal control uses direct `syscall` ioctls on Linux and an `stty`
  fallback elsewhere (build-tagged, no external deps)
- **Style helpers** — synchronized (tear-free) output with `BeginSync`/`EndSync`,
  8-color `SetFg`/`SetBg`/`ResetAttr`, and OSC-8 `Hyperlink` for clickable links
- **Input** — goroutine + channel byte reader for async loops that select on
  input alongside other event sources (the channel-friendly counterpart to a
  blocking `f.Read`). `C()` exposes the channel.
- **Events** / **Decode** — full key decoder: `Key` (named keys, text runes,
  `Mods`), `Mouse` (SGR, wheel, drag), and bracketed `Paste`. Reads legacy,
  xterm-modifier and kitty CSI u encodings, and tells a lone Escape from a
  sequence with a short timeout (`EscTimeout`)
- **ReadEscape** / **EscapeKind** — deprecated. Use `Input.Events` or
  `Decode`. `ReadEscape` blocks after a lone Escape until the next key
  arrives, and it does not decode most keys
- **Frame** — a full-screen cell grid (`Set`, `Fill`, `Box`, width-aware `Text`) whose
  `Flush` writes only the rows that changed since the previous frame, then
  places the cursor as `Frame.Cursor` says (position and shape)
- **Draw helpers** — `WriteClipped` (move + clear-line + display-width-clipped
  write), `DrawBox` (titled bordered modal frame), `WrapPlain` (paragraph-aware
  wrap), `HeaderLine` (two-column status/help row)
- **Widgets** — `Picker` (searchable scrollable list), `Prompt` (one-line
  text input) and `Confirm` (yes/no question): modals that take keys from
  your event loop (`Key`) and draw over your frame (`Draw`); and `Spinner`
  (caller-driven braille progress indicator)
- **Viewport** — scrollback window with `Scroll` / `Bottom` / `Visible`
- **Text engine** — `DisplayWidth` and `Wrap` honoring combining marks and
  East-Asian wide/fullwidth runes

## Install

```
go get github.com/zo-ll/tide
```

## Usage sketch

```go
term, _ := tide.Open(in, out)
term.EnterRaw()
term.EnterAltScreen()
term.EnableMouse()
term.EnableKittyKeys(tide.KittyDisambiguate)
defer term.Close()
defer term.WatchResize(redraw)()

in := tide.NewInput(term.In)
events := in.Events()
var prev *tide.Frame
for {
    select {
    case <-resize:
        prev = nil // full redraw
    case ev := <-events:
        // ev.Kind is EventKey, EventPaste or EventMouse
    }
    size := term.Size()
    f := tide.NewFrame(size.Cols, size.Rows)
    f.Text(0, 0, "hello", "\x1b[1m")
    f.Cursor = tide.Cursor{Visible: true, X: 5, Y: 0, Shape: tide.CursorBar}
    tide.BeginSync(term.Out)
    f.Flush(term.Out, prev)
    tide.EndSync(term.Out)
    prev = f
}

// modal: keep it while it is open
picker := &tide.Picker{Title: "choose", Items: items}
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

## Scope

tide is deliberately not:
- a reactive/component framework
- a line editor (the old blocking `Editor` was removed; async apps build their
  own input handling on `Input.Events`)
- an app scaffold — there is no `App.Run`; your loop owns control flow

## Status

Small, stable core. One real consumer: [`trex`](https://github.com/zo-ll/trex).
`Picker`/`Prompt`/`Confirm` are covered by scripted key tests.

## License

MIT
