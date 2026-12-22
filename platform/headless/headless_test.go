package headless

import (
	"image"
	"image/color"
	"sync"
	"testing"

	"browser/platform/internal/ptypes"
)

var _ ptypes.Window = (*Window)(nil)
var _ ptypes.Clipboard = (*Window)(nil)

func TestPresentDirty(t *testing.T) {
	w := New(10, 10)
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	if err := w.Present(img, image.Rect(2, 2, 4, 4)); err != nil {
		t.Fatal(err)
	}
	fb := w.Image()
	if got := fb.RGBAAt(3, 3); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("inside dirty: %v", got)
	}
	if got := fb.RGBAAt(5, 5); got != (color.RGBA{}) {
		t.Errorf("outside dirty: %v", got)
	}
	n, r := w.PresentCount()
	if n != 1 || r != image.Rect(2, 2, 4, 4) {
		t.Errorf("count %d rect %v", n, r)
	}
	// Dirty rect outside the window is clipped.
	if err := w.Present(img, image.Rect(-5, -5, 50, 50)); err != nil {
		t.Fatal(err)
	}
}

func TestEventsAndClose(t *testing.T) {
	w := New(4, 4)
	w.SetTitle("hi")
	w.SetCursor(ptypes.CursorPointer)
	if w.Title() != "hi" || w.Cursor() != ptypes.CursorPointer {
		t.Fatal("title/cursor not recorded")
	}
	if err := w.Inject(ptypes.KeyEvent{Key: "a", Down: true}); err != nil {
		t.Fatal(err)
	}
	if err := w.Resize(8, 6); err != nil {
		t.Fatal(err)
	}
	if e := <-w.Events(); e.(ptypes.KeyEvent).Key != "a" {
		t.Fatalf("got %#v", e)
	}
	if e := <-w.Events(); e != (ptypes.ResizeEvent{W: 8, H: 6}) {
		t.Fatalf("got %#v", e)
	}
	if x, y := w.Size(); x != 8 || y != 6 {
		t.Fatal("size")
	}
	// Blocked injectors are released by Close.
	var wg sync.WaitGroup
	for i := 0; i < 2000; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); w.Inject(ptypes.CloseEvent{}) }()
	}
	w.Close()
	wg.Wait()
	for range w.Events() {
	}
	if err := w.Inject(ptypes.CloseEvent{}); err != ErrClosed {
		t.Fatalf("inject after close: %v", err)
	}
	if err := w.Present(image.NewRGBA(image.Rect(0, 0, 1, 1)), image.Rect(0, 0, 1, 1)); err != ErrClosed {
		t.Fatal("present after close")
	}
	w.Close()
}

func TestClipboard(t *testing.T) {
	w := New(1, 1)
	w.WriteClipboard("héllo")
	if s, _ := w.ReadClipboard(); s != "héllo" {
		t.Fatal(s)
	}
}
