# platform — status and known gaps

## Backend selection
`platform.Open` (platform/open_unix.go; per-OS files for windows/darwin):
`$BROWSER_PLATFORM=x11|wayland` forces a backend; otherwise Wayland when
`$WAYLAND_DISPLAY` is set and the compositor accepts the connection, else X11
when `$DISPLAY` is set, else `ErrNoDisplay`. On X11 the size passed to Open
is device pixels, on Wayland logical pixels.

## Optional interfaces (type-assert on platform.Window)
| Interface | x11 | wayland | headless |
|---|---|---|---|
| `Clipboard` (Read/WriteClipboard) | CLIPBOARD, INCR both ways | wl_data_device | yes |
| `PrimarySelection` (Read/WritePrimary) | PRIMARY | zwp_primary_selection_v1 (if offered) | no |
| `Scaler` (ScaleFactor) + `ScaleEvent` | Xft.dpi/96, `$BROWSER_SCALE` | output scale / preferred_buffer_scale / fractional-scale-v1 | no |
| `Fullscreener` (SetFullscreen, IsFullscreen) | _NET_WM_STATE (or resize to screen without a WM) | xdg_toplevel.set_fullscreen | no |
| `Iconer` (SetIcon) | _NET_WM_ICON (default globe) | no (app_id "browser-go" instead) | no |

Coordinates, Size(), wheel pixel deltas and Present are always device
pixels; `ScaleFactor()` is device px per CSS px. See ui/TODO.md
"Requests from platform" for how the ui should use these.

## Shared internals
- `platform/internal/keysym`: keysym <-> Unicode, keysym names (generated
  from keysymdef.h + XF86keysym.h), DOM key values, evdev -> DOM code.
- `platform/internal/compose`: Compose file parser + sequence state machine
  (`$XCOMPOSEFILE`, `~/.XCompose`, locale file via compose.dir, fallback
  en_US.UTF-8), bounded size/depth/sequences; used by x11 and wayland.
- `platform/internal/xkb`: XKB text keymap parser/evaluator (keycodes,
  types, compat interprets for vmod mapping, symbols, modifier_map, groups,
  Lock capitalization); used by wayland.

## Running the integration tests
Tests never touch `$DISPLAY` or `$WAYLAND_DISPLAY`; they run only against an
explicitly named private test server:

    Xvfb :91 -screen 0 1280x800x24 -nolisten tcp &
    BROWSER_X11_TEST_DISPLAY=:91 go test ./platform/x11/

    weston --backend=headless --socket=wayland-browsergo-test --idle-time=0 --no-config &
    BROWSER_WAYLAND_TEST_DISPLAY=wayland-browsergo-test go test ./platform/wayland/ ./platform/
    # HiDPI: add --scale=2 to weston and BROWSER_WAYLAND_TEST_SCALE=2

Auth/TCP test (MIT-MAGIC-COOKIE-1 via a private Xauthority file):

    xauth -f /tmp/xa add :92 MIT-MAGIC-COOKIE-1 0123456789abcdef0123456789abcdef
    Xvfb :92 -auth /tmp/xa -listen tcp &
    BROWSER_X11_TEST_AUTH_DISPLAY=:92 BROWSER_X11_TEST_XAUTH=/tmp/xa go test ./platform/x11/

The Wayland package also has an in-process fake compositor (fake_test.go)
that always runs: input, keymaps over fds, compose, clipboard/primary,
scales, frame pacing and hostile-compositor tests.

Set `BROWSER_X11_QUIET=1` / `BROWSER_WAYLAND_QUIET=1` to silence logging,
`BROWSER_WAYLAND_DEBUG=1` to log every Wayland event.

## Known gaps (x11)
- Compose/dead keys come from the system Compose file, parsed once per
  process. No XIM / input method servers, so no CJK input.
- Keymap updates follow XKB new-keyboard and map-change events when XKB is
  on (core MappingNotify otherwise). The core keymap is still read with
  GetKeyboardMapping; no full XKB interpretation. KeyEvent.Code assumes
  evdev keycodes (Xorg, Xvfb, Xwayland).
- No XInput2: no smooth/high-resolution scrolling, no touch, no tablet
  pressure. Wheel = 48px per notch (DeltaPixel).
- HiDPI: `ScaleFactor()` = Xft.dpi/96 from RESOURCE_MANAGER (clamped 0.5–8,
  `$BROWSER_SCALE` overrides); live changes emit `ScaleEvent`. RANDR
  per-monitor DPI is not used.
- No MIT-SHM (requires SysV shm syscalls) — PutImage over the socket only.
- Clipboard: CLIPBOARD and PRIMARY with UTF8_STRING/STRING/TEXT/TARGETS and
  INCR both ways. Reads capped at 4 MiB for a single property and 64 MiB
  over INCR; served text up to 64 MiB; at most 8 concurrent INCR sends, idle
  ones dropped after 10 s. No drag and drop (XDND). A stale SelectionClear
  arriving after we re-take a selection still clears ownership.
- Cursors come from the core "cursor" font only (no Xcursor themes / ARGB
  cursors).
- Window icon: default globe in `_NET_WM_ICON` (16/32/48); no WM_HINTS icon
  pixmap. Fullscreen via the WM (or resize-to-screen without one); no
  maximize/minimize or move/resize API.
- Single top-level window per connection.
- Visuals: TrueColor/DirectColor 15/16/24/32-bit only (no PseudoColor).

## Known gaps (wayland)
- Linux only (memfd/SCM_RIGHTS); `WAYLAND_SOCKET` (inherited fd) unsupported.
- No input method (zwp_text_input_v3); if added, reuse ptypes/ime.go's
  CompositionEvent/TextInput. Compose works via the Compose file.
- Key repeat is client-side (repeat_info); wl_keyboard v10 compositor-side
  repeat is not bound (seat is bound at v8).
- No client-side decorations: with xdg-decoration we request server-side;
  without it (weston, GNOME) the window has no title bar/borders.
- No touch, tablet, pointer constraints, relative pointer, drag and drop or
  xdg-activation; no window icon protocol (xdg-toplevel-icon).
- Drawn fallback cursors are simple black/white shapes (no cursor theme
  loading); cursor-shape-v1 is used when offered.
- shm only (no dmabuf); one wl_shm_pool per buffer, at most 3 buffers.
  Present defers the commit while a frame callback is outstanding (pacing);
  if the compositor never answers frame callbacks, commits resume after 1s.
- After `xdg_toplevel.configure` with a new size, the compositor waits for
  the ui to Present a frame of the new size.
- XKB: no actions (the compositor tracks modifier state), no Ctrl
  transformation, groups always wrap; `include` is not resolved (compiled
  keymaps never contain it).

## Notes for other packages
- KeyEvent.Text is the inserted text (empty when Ctrl/Alt/Meta held, and for
  dead/compose keys mid-sequence: Key "Dead"/"Compose"); there is no
  separate text-input event. Engine should insert Text on keydown.
- Present treats image coordinates as window coordinates and ignores alpha.
- ExposeEvent: the backend keeps no copy of the window contents; repaint
  (or re-Present the back buffer) for the given rect.
