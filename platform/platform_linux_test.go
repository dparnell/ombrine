package platform_test

import (
	"os"
	"testing"

	"browser/platform"
	"browser/platform/wayland"
)

var (
	_ platform.Window           = (*wayland.Window)(nil)
	_ platform.Clipboard        = (*wayland.Window)(nil)
	_ platform.PrimarySelection = (*wayland.Window)(nil)
	_ platform.Scaler           = (*wayland.Window)(nil)
	_ platform.Fullscreener     = (*wayland.Window)(nil)
)

// TestOpenPicksWayland runs only against an explicitly named test
// compositor (never the session's).
func TestOpenPicksWayland(t *testing.T) {
	d := os.Getenv("BROWSER_WAYLAND_TEST_DISPLAY")
	if d == "" {
		t.Skip("BROWSER_WAYLAND_TEST_DISPLAY not set")
	}
	t.Setenv("WAYLAND_DISPLAY", d)
	t.Setenv("DISPLAY", ":59000")
	t.Setenv("BROWSER_PLATFORM", "")
	win, err := platform.Open("x", 50, 40)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	if _, ok := win.(*wayland.Window); !ok {
		t.Fatalf("got %T", win)
	}
	t.Setenv("BROWSER_PLATFORM", "x11")
	if _, err := platform.Open("x", 50, 40); err == nil {
		t.Fatal("BROWSER_PLATFORM=x11 did not force X11")
	}
}
