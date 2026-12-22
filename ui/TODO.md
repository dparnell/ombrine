# ui — TODO

## Requests from platform

The platform layer now has a Wayland backend and new optional window
interfaces. Everything below is additive: the ui builds unchanged, but these
changes are needed to use the new features. All event coordinates,
`Size()`, wheel pixel deltas and `Present` stay in **device pixels** on
every backend.

### 1. HiDPI: `platform.Scaler` + `platform.ScaleEvent`
`ScaleFactor()` is device px per CSS px (X11: Xft.dpi/96 or
`$BROWSER_SCALE`; Wayland: output/preferred/fractional scale, e.g. 1.25).
- In `Run`, after `platform.Open`: if `s, ok := win.(platform.Scaler); ok`
  and the user did not pass an explicit DPR, set `b.scale = s.ScaleFactor()`
  and use it as the default page zoom (`cfg.DPR`, `tab.zoom`). Keep
  "100%" in the zoom indicator relative to `b.scale`, as it already is
  relative to `cfg.DPR`, and make the steps in `zoom()` multiples of
  `b.scale` (they are absolute today, so Ctrl+wheel on a 2x display would
  snap to 2.0 regardless).
- Chrome: draw it at `b.scale`: `painter{..., scale: b.scale}` and replace
  the constant `chromeH` with `chromeH*b.scale` (rounded) wherever it is used
  as a device-pixel offset (`pageSize`, mouse/wheel Y offsets,
  `dirty` rect in present, hit testing).
- Handle `case platform.ScaleEvent:` in `Browser.handle`: set `b.scale =
  e.Scale`, rescale every tab's zoom by `new/old` (so a user zoom level is
  kept), apply it with `t.page.SetZoom(t.zoom)` (engine/page.go), mark chrome
  and page dirty. A
  `ResizeEvent` with the new device size usually follows.
- Wayland note: `platform.Open(title, w, h)` takes **logical** pixels on
  Wayland (the buffer is w*scale × h*scale), device pixels on X11. Passing
  `cfg.Width, cfg.Height+chromeH` unchanged is right for Wayland; on X11 with
  a scale ≠ 1 the window will look small (optionally multiply by the scale
  after Open and resize — there is no resize API yet, so just accept it).

### 2. Fullscreen: `platform.Fullscreener`
`SetFullscreen(on bool) error`, `IsFullscreen() bool`.
- Bind F11 in `handleKey` to `SetFullscreen(!IsFullscreen())` when the window
  implements it.
- Page Fullscreen API (`element.requestFullscreen()` /
  `document.exitFullscreen()`, via the engine): call `SetFullscreen(true/false)`.
  Escape should exit fullscreen.
- It is asynchronous: do not resize yourself; the backend sends a
  `ResizeEvent` when the WM/compositor applies it. After each `ResizeEvent`,
  query `IsFullscreen()` to keep `document.fullscreenElement` and the
  chrome visibility in sync (optionally hide the tab/tool bars while
  fullscreen).

### 3. PRIMARY selection: `platform.PrimarySelection`
`ReadPrimary() (string, error)`, `WritePrimary(text string) error`.
- Whenever a mouse or keyboard selection ends non-empty (address bar
  selection in `handleKey`/`handleMouse`, page text selection reported by
  the engine), call `WritePrimary(selectedText)`. Do not clear it when the
  selection collapses.
- On a middle-button `MouseDown` (`e.Button == platform.ButtonMiddle`) over
  the address bar or an editable page element, call `ReadPrimary()` and
  insert the text at the click position (middle-click on a tab keeps closing
  the tab, as now). Reads can block up to ~3 s with a stalled owner: run
  them off the render path (goroutine + `b.post`).

### 4. Window icon: `platform.Iconer` (optional)
X11 sets a default globe icon. `SetIcon(img image.Image) error` may be
called, e.g. with a branded icon or the active tab's favicon. Wayland has no
icon request; the compositor uses the app_id `browser-go` (a
`browser-go.desktop` file with `Icon=` is the packaging-side answer).

### 5. Clipboard / keys (no change required)
- `Clipboard` now also works on Wayland, and large X11 transfers (INCR, up
  to 64 MiB) work. `ReadClipboard` may take seconds with a slow owner; call
  it off the render path if possible.
- `KeyEvent.Text` already carries Compose/dead-key results. Keydowns in the
  middle of a sequence have `Key: "Dead"` or `"Compose"` and empty Text:
  insert nothing for them (current behaviour of inserting `Text` is right).
- Wayland wheel events: smooth (high-resolution) wheels and touchpads give
  fractional `DY`/`DX` in device pixels (one notch = 48 CSS px × scale), so
  scrolling code must accept small/fractional deltas.
