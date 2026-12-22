// Command windemo opens a window, draws a gradient and echoes input
// events to stdout. It is a manual test of the platform layer.
//
//	DISPLAY=:91 go run ./platform/cmd/windemo
//
// Keys: c cycles the cursor, t changes the title, y copies text to the
// clipboard, p prints the clipboard, m sets the PRIMARY selection (a
// middle click prints it), f toggles fullscreen, s prints the scale
// factor, q or Escape quits.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"os"
	"time"

	"browser/platform"
	"browser/platform/x11"
)

func gradient(img *image.RGBA, phase int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((phase * 8) & 255), 255})
		}
	}
}

func main() {
	display := flag.String("display", "", "X display (default $DISPLAY)")
	width := flag.Int("w", 640, "width")
	height := flag.Int("h", 400, "height")
	flag.Parse()

	var win platform.Window
	var err error
	if *display != "" {
		win, err = x11.OpenDisplay(*display, "windemo ✓", *width, *height)
	} else {
		win, err = platform.Open("windemo ✓", *width, *height)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "windemo:", err)
		os.Exit(1)
	}
	defer win.Close()

	w, h := win.Size()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	phase := 0
	gradient(img, phase)
	cursor := platform.CursorDefault
	var mouse image.Point

	for ev := range win.Events() {
		fmt.Printf("%T %+v\n", ev, ev)
		switch e := ev.(type) {
		case platform.ExposeEvent:
			win.Present(img, e.Rect)
		case platform.ResizeEvent:
			img = image.NewRGBA(image.Rect(0, 0, e.W, e.H))
			gradient(img, phase)
			win.Present(img, img.Rect)
		case platform.CloseEvent:
			return
		case platform.MouseEvent:
			if e.Kind == platform.MouseMove && e.Buttons&platform.ButtonsLeft != 0 {
				// Paint a small square while dragging.
				r := image.Rect(e.X-3, e.Y-3, e.X+3, e.Y+3).Intersect(img.Rect)
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
					}
				}
				win.Present(img, r)
			}
			if e.Kind == platform.MouseDown && e.Button == platform.ButtonMiddle {
				if ps, ok := win.(platform.PrimarySelection); ok {
					s, err := ps.ReadPrimary()
					fmt.Printf("primary: %q %v\n", s, err)
				}
			}
			mouse = image.Pt(e.X, e.Y)
		case platform.WheelEvent:
			phase += int(e.DY / 16)
			gradient(img, phase)
			win.Present(img, img.Rect)
		case platform.KeyEvent:
			if !e.Down {
				continue
			}
			switch e.Key {
			case "q", "Escape":
				return
			case "c":
				cursor = (cursor + 1) % platform.Cursor(platform.NumCursors)
				win.SetCursor(cursor)
				fmt.Println("cursor:", cursor)
			case "t":
				win.SetTitle(fmt.Sprintf("windemo %s — mouse at %v", time.Now().Format("15:04:05"), mouse))
			case "y":
				if cb, ok := win.(platform.Clipboard); ok {
					fmt.Println("copy:", cb.WriteClipboard("windemo says héllo"))
				}
			case "f":
				if fs, ok := win.(platform.Fullscreener); ok {
					fmt.Println("fullscreen:", fs.SetFullscreen(!fs.IsFullscreen()))
				}
			case "s":
				if sc, ok := win.(platform.Scaler); ok {
					fmt.Println("scale factor:", sc.ScaleFactor())
				}
			case "m":
				if ps, ok := win.(platform.PrimarySelection); ok {
					fmt.Println("primary:", ps.WritePrimary("windemo primary ✓"))
				}
			case "p":
				if cb, ok := win.(platform.Clipboard); ok {
					s, err := cb.ReadClipboard()
					fmt.Printf("paste: %q %v\n", s, err)
				}
			}
		}
	}
}
