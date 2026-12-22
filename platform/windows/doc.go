// Package windows is the Win32 backend of package platform: a pure-Go
// (no cgo) top-level window built on user32/gdi32/imm32 through the
// standard library's syscall package.
//
// Each Window owns a dedicated, locked OS thread that creates the HWND and
// runs its message loop. The window procedure never blocks on the
// application: events go into an unbounded-but-capped queue (mouse moves
// and wheel deltas are coalesced) that a forwarder goroutine drains into
// the Events channel. Calls from other goroutines that must run on the
// window thread (title, cursor, fullscreen, icon, IME placement, close)
// are queued and the loop is woken with PostMessage(WM_APP+n).
//
// Presenting copies the dirty rectangle of the caller's RGBA back buffer
// into a persistent BGRA DIB section and repaints that rectangle with
// BitBlt from WM_PAINT, so expose/resize repaints never need the
// application except for areas that were never presented.
//
// The implementation files carry //go:build windows; on other systems
// the package is empty (and so are the pure-Go key tables' tests aside).
package windows
