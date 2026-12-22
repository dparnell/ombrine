# platform — status and known gaps

## Running the X11 integration tests
Integration tests never touch `$DISPLAY`; they run only against an explicitly
named test server:

    Xvfb :91 -screen 0 1280x800x24 -nolisten tcp &
    BROWSER_X11_TEST_DISPLAY=:91 go test ./platform/x11/

Auth/TCP test (MIT-MAGIC-COOKIE-1 via a private Xauthority file):

    xauth -f /tmp/xa add :92 MIT-MAGIC-COOKIE-1 0123456789abcdef0123456789abcdef
    Xvfb :92 -auth /tmp/xa -listen tcp &
    BROWSER_X11_TEST_AUTH_DISPLAY=:92 BROWSER_X11_TEST_XAUTH=/tmp/xa go test ./platform/x11/

Set `BROWSER_X11_QUIET=1` to silence X error logging.

## Known gaps (x11)
- No input method / compose support (XIM, dead-key composition): dead keys
  report `Key: "Dead"` and produce no text.
- KeyEvent.Code assumes evdev keycodes (Xorg, Xvfb, Xwayland); other servers
  (e.g. XQuartz, very old XFree86 kbd driver) give "" codes.
- Core-protocol keymap only (no full XKB interpretation); level 3 (AltGr) via
  Mod5/ISO_Level3_Shift and group 2 via Mode_switch/XKB group bits.
- No XInput2: no smooth/high-resolution scrolling, no touch, no tablet
  pressure. Wheel = 48px per notch (DeltaPixel).
- No HiDPI detection (Xft.dpi / RANDR); everything is device pixels.
- No MIT-SHM (requires SysV shm syscalls) — PutImage over the socket only,
  so full-window presents of large windows cost a socket copy.
- Clipboard: CLIPBOARD selection with UTF8_STRING/STRING/TEXT/TARGETS only;
  no INCR transfers (>~4 MiB or > max request size refused), no PRIMARY
  selection, no drag and drop (XDND).
- Cursors come from the core "cursor" font only (no Xcursor themes / ARGB
  cursors); nesw/nwse resize use corner glyphs.
- No window icon (_NET_WM_ICON), no fullscreen/maximize requests, no
  programmatic resize/move API on the Window interface.
- Single top-level window per connection; multiple windows open multiple
  connections.
- Visuals: TrueColor/DirectColor 15/16/24/32-bit only (no PseudoColor).

## Notes for other packages
- KeyEvent.Text is the inserted text (empty when Ctrl/Alt/Meta held); there
  is no separate text-input event. Engine should insert Text on keydown.
- Present treats image coordinates as window coordinates and ignores alpha.
- ExposeEvent: the backend keeps no copy of the window contents; repaint
  (or re-Present the back buffer) for the given rect.
