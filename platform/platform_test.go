//go:build !windows && !darwin

package platform_test

import (
	"runtime"
	"testing"

	"browser/platform"
	"browser/platform/headless"
	"browser/platform/x11"
)

var (
	_ platform.Window    = (*x11.Window)(nil)
	_ platform.Clipboard = (*x11.Window)(nil)
	_ platform.Window    = (*headless.Window)(nil)
)

// noDisplays clears every variable that could make Open reach a real
// display: tests must never open windows on the user's session.
func noDisplays(t *testing.T) {
	if runtime.GOOS == "rs2" {
		t.Skip("Presentation Manager needs no display variable")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("BROWSER_PLATFORM", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
}

func TestOpenWithoutDisplay(t *testing.T) {
	noDisplays(t)
	if w, err := platform.Open("x", 10, 10); err != platform.ErrNoDisplay || w != nil {
		t.Fatalf("got %v %v", w, err)
	}
	t.Setenv("DISPLAY", ":59000") // nothing listens there
	if w, err := platform.Open("x", 10, 10); err == nil || w != nil {
		t.Fatalf("got %v %v", w, err)
	}
}

func TestOpenBackendSelection(t *testing.T) {
	noDisplays(t)
	// A WAYLAND_DISPLAY nobody listens on (in a private runtime dir)
	// falls back to X11, which fails too (no server on :59000).
	t.Setenv("WAYLAND_DISPLAY", "wayland-browsergo-none")
	t.Setenv("DISPLAY", ":59000")
	if w, err := platform.Open("x", 10, 10); err == nil || w != nil {
		t.Fatalf("got %v %v", w, err)
	}
	// Wayland only: its own error, not ErrNoDisplay.
	t.Setenv("DISPLAY", "")
	if w, err := platform.Open("x", 10, 10); err == nil || err == platform.ErrNoDisplay || w != nil {
		t.Fatalf("got %v %v", w, err)
	}
	t.Setenv("BROWSER_PLATFORM", "bogus")
	if _, err := platform.Open("x", 10, 10); err == nil {
		t.Fatal("bogus BROWSER_PLATFORM accepted")
	}
	t.Setenv("BROWSER_PLATFORM", "x11")
	t.Setenv("DISPLAY", ":59000")
	if _, err := platform.Open("x", 10, 10); err == nil {
		t.Fatal("expected X11 connect error")
	}
}

func TestCursorFromCSS(t *testing.T) {
	if platform.CursorFromCSS("pointer") != platform.CursorPointer || platform.CursorFromCSS("bogus") != platform.CursorDefault {
		t.Fatal("CursorFromCSS")
	}
	if platform.CursorNone.String() != "none" || (platform.ModShift|platform.ModCtrl).String() != "Shift+Ctrl" {
		t.Fatal("String")
	}
}
