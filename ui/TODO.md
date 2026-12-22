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

## Requests from platform/darwin

The macOS backend (`platform/darwin`, selected by `platform.Open` on
GOOS=darwin) needs one structural change in `cmd/browser` and a few ui
adjustments. Linux/Windows behaviour is unchanged by all of them
(`platform.RunMain` just calls its argument there).

### 1. Run the GUI inside `platform.RunMain` (required on macOS)
AppKit only works on the process's main thread, and that thread must run the
Cocoa event loop. `platform.Open` therefore only works while
`platform.RunMain` runs; otherwise it returns `darwin.ErrNoMainLoop`.
Exact change in `cmd/browser/main.go`:

```go
import "runtime"
import "browser/platform"

// keep main() on the main OS thread (AppKit requirement on macOS)
func init() { runtime.LockOSThread() }

// in main(), replace
//	if err := ui.Run(cfg); err != nil { ... os.Exit(1) }
// with
	var runErr error
	platform.RunMain(func() { runErr = ui.Run(cfg) })
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "browser:", runErr)
		os.Exit(1)
	}
```
(The headless path does not need RunMain.) `ui.Run` itself needs no change:
it can keep calling `platform.Open` and looping over `Events()` on its own
goroutine. Do not call `os.Exit` from inside the RunMain function while
windows are open if avoidable; return instead (RunMain returns when the
function returns). The darwin package also locks the main goroutine in its
own `init`, but the explicit `init` above documents the requirement.
`platform/darwin/cmd/macdemo` is a complete example. (`platform/cmd/windemo`
calls `platform.Open` from `main` without RunMain, so it fails on macOS with
ErrNoMainLoop; its owner may wrap it the same way.)

### 2. Command is the accelerator key
`platform.KeyEvent.Mods` reports ⌘ as `ModMeta` and Option as `ModAlt`
(DOM: metaKey/altKey). The ui's shortcuts test `Ctrl`; on darwin they should
test Meta instead (⌘L, ⌘T, ⌘W, ⌘R, ⌘Q, ⌘C/⌘V/⌘X/⌘A in the address bar,
⌘+/⌘-/⌘0 zoom, ⌘[ and ⌘] or ⌘←/⌘→ for back/forward, ⌘⌥I etc.). Suggested:
`accel := e.Mods.Ctrl(); if runtime.GOOS == "darwin" { accel = e.Mods.Meta() }`
and use `accel` where `ctrl` is used for shortcuts (Ctrl+Tab /
Ctrl+Shift+Tab for tab switching stays Ctrl on macOS too, and Ctrl+wheel zoom
can accept either). The engine's text editing shortcuts (engine/edit.go,
engine/input.go: Ctrl+A/C/V/X/Z, word movement with Ctrl+arrows) need the
same mapping on darwin (word movement is Option+arrows, line start/end is
⌘←/⌘→, document start/end ⌘↑/⌘↓) — please forward to engine.
- The Edit menu's Cut/Copy/Paste/Select All/Undo/Redo arrive as the
  ordinary ⌘X/⌘C/⌘V/⌘A/⌘Z/⇧⌘Z KeyEvents (also when picked with the mouse).
- ⌘Q (app menu → Quit) arrives as a `CloseEvent` on every window; quit by
  returning from `ui.Run`.

### 3. Option-typed characters
On macOS Option is a text modifier (Option+A = "å", Option+L = "@" on German
layouts). When Option produced text the darwin backend reports
`ModAltGraph` instead of `ModAlt` (like AltGr on X11), so the existing
`e.Text != "" && !ctrl && !e.Mods.Alt()` insertion rule keeps working. Do
not treat `ModAltGraph` as a shortcut modifier.

### 4. HiDPI (Retina) and window size
`platform.Open(title, w, h)` takes **points** (logical pixels) on macOS, like
Wayland; `Size()`, mouse coordinates and `Present` are device pixels
(`ScaleFactor()` = 2 on Retina). Everything in "Requests from platform §1"
(Scaler/ScaleEvent) applies unchanged; without it pages render at half size
on Retina displays.

### 5. IME (platform.TextInput / CompositionEvent)
macOS input methods (Japanese/Chinese/Korean, dead keys such as Option+E then
E = "é", the accent menu) are fully driven by the backend. To support them
the ui/engine should, when an editable element or the address bar has focus:
call `win.(platform.TextInput).SetTextInputRect(caretRect)` (device pixels)
on focus and whenever the caret moves, call `SetPreeditInline(true)`, and draw
`CompositionUpdate.Text` underlined at the caret (macOS never draws the
preedit itself for custom views; without inline drawing the user only sees
the candidate window). Committed text arrives as a normal KeyEvent pair, so
plain typing keeps working without any of this. A KeyEvent with
`Key: "Process"` (or "Dead") is consumed by the input method: insert nothing
for it.

### 6. Fullscreen
Bind ⌃⌘F to `Fullscreener.SetFullscreen(!IsFullscreen())` on darwin (the
View menu's "Enter Full Screen" item already toggles it natively and the
backend reports the change with a ResizeEvent).

## Requests from platform/windows
The Win32 backend (`platform/windows`, selected by `platform.Open` on
GOOS=windows) implements Window, Clipboard, Scaler, Fullscreener, Iconer and
TextInput. Verified on Windows 11 and under wine; these items are needed for
a polished Windows build.

### 1. HiDPI (Scaler/ScaleEvent) is essential on Windows
The process is per-monitor DPI aware (v2), so Windows does not bitmap-scale
the window: at 125%/150%/200% display scaling, pages render physically small
unless the ui sets DPR from `win.(platform.Scaler).ScaleFactor()` and handles
`platform.ScaleEvent` (sent when the window moves to a monitor with another
DPI, followed by a ResizeEvent). `platform.Open(title, w, h)` takes **device
pixels** on Windows (like X11); multiply the requested size by ScaleFactor()
after opening, or open at w*scale (the scale is only known after Open).
Wheel pixel deltas are already scaled (16 px per line × scale).

### 2. IME placement (platform.TextInput)
Microsoft IMEs work through IMM32: committed text arrives as a KeyEvent pair
(so typing works today), and CompositionEvents are emitted. Without
`SetTextInputRect(caretRect)` (device pixels, call on focus and whenever the
caret moves) the IME composition/candidate windows appear at the window's
top-left corner instead of at the caret. With `SetPreeditInline(true)` the
ui must draw `CompositionUpdate.Text` itself; leave it false to let the IME
show its own floating composition window.
KeyEvents with `Key: "Process"` (VK_PROCESSKEY) are consumed by the IME:
insert nothing for them.

### 3. Windows paths in the address bar / command line (ui + netload)
- `ui.ResolveInput("page.html")` on Windows produces
  `file://Z:%5Ctmp%5C...` (backslashes escaped, no third slash). It should
  produce `file:///Z:/tmp/.../page.html` (filepath.ToSlash + leading "/").
- netload `filePath` maps `file:///C:/x/y.html` to `\C:\x\y.html`, which does
  not exist; on Windows strip the leading "/" before a drive letter
  (`/C:/...` → `C:\...`). Workaround that works today: `file:///Users/...`
  (drive-relative).

### 4. Fonts on Windows (gfx/text)
CJK and emoji render as tofu on Windows 11 (and the tab title's "✓"): the
font database should scan `%WINDIR%\Fonts` (and
`%LOCALAPPDATA%\Microsoft\Windows\Fonts`) and use Segoe UI / Segoe UI
Symbol / Segoe UI Emoji / Yu Gothic / Microsoft YaHei / Malgun Gothic as
fallbacks.

### 5. Keys
Ctrl/Alt shortcuts arrive with Text "" and Key = the unshifted character
("c" for Ctrl+C); AltGr text (e.g. German AltGr+Q = "@") arrives with
`ModAltGraph` (Ctrl/Alt cleared) and Text set. Alt+F4 closes (CloseEvent);
Alt alone does not open a menu. F11 is a natural binding for
`Fullscreener.SetFullscreen`.
