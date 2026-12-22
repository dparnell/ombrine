package platform_test

import (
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

func TestOpenWithoutDisplay(t *testing.T) {
	t.Setenv("DISPLAY", "")
	if w, err := platform.Open("x", 10, 10); err != platform.ErrNoDisplay || w != nil {
		t.Fatalf("got %v %v", w, err)
	}
	t.Setenv("DISPLAY", ":59000") // nothing listens there
	if w, err := platform.Open("x", 10, 10); err == nil || w != nil {
		t.Fatalf("got %v %v", w, err)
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
