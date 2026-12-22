package engine

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Animated images: frame timers, delay clamping, loop counts, partial
// repaint and pausing while hidden.

// testGIF encodes a 20x20 GIF with one solid frame per color.
func testGIF(t *testing.T, colors []color.RGBA, delay10ms, loop int) []byte {
	t.Helper()
	g := &gif.GIF{LoopCount: loop}
	for _, c := range colors {
		f := image.NewPaletted(image.Rect(0, 0, 20, 20), palette.Plan9)
		idx := uint8(f.Palette.Index(c))
		for i := range f.Pix {
			f.Pix[i] = idx
		}
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, delay10ms)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var (
	red   = color.RGBA{255, 0, 0, 255}
	green = color.RGBA{0, 255, 0, 255}
	blue  = color.RGBA{0, 0, 255, 255}
)

func animServer(t *testing.T, files map[string][]byte, page string) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "image/gif")
			w.Write(b)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(page))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestFrameDelayRule(t *testing.T) {
	for _, c := range []struct{ in, want time.Duration }{
		{0, 100 * time.Millisecond}, {10 * time.Millisecond, 100 * time.Millisecond},
		{20 * time.Millisecond, 20 * time.Millisecond}, {time.Second, time.Second},
	} {
		if got := frameDelay(c.in); got != c.want {
			t.Errorf("frameDelay(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestAnimatedGIFPlaysOnce(t *testing.T) {
	// GIF loop count -1: no NETSCAPE extension, the animation plays once
	s := animServer(t, map[string][]byte{"/a.gif": testGIF(t, []color.RGBA{red, green, blue}, 3, -1)},
		`<body style="margin:0"><img id=a src="/a.gif" style="display:block;width:20px;height:20px"><img src="/still.gif"></body>`)
	var mu sync.Mutex
	var rects []image.Rectangle
	tp := newTestPage(t, false, func(c *Config) {
		c.OnFrame = func(img *image.RGBA, r image.Rectangle) {
			mu.Lock()
			rects = append(rects, r)
			mu.Unlock()
		}
	})
	tp.load(s.URL + "/")
	tp.waitFor("animation finished", func(d *Doc) bool {
		return len(d.ds.anims) == 1 && d.ds.anims[0].anim.done || len(d.ds.anims) == 0 && tp.frames > 0
	})
	// the last frame stays
	time.Sleep(100 * time.Millisecond)
	img, err := tp.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(10, 10); c.B < 200 || c.R > 50 || c.G > 50 {
		t.Errorf("final frame pixel %v, want blue", c)
	}
	// frame changes repainted only the image box
	mu.Lock()
	defer mu.Unlock()
	partial := 0
	for _, r := range rects {
		if r.Dx() < 100 && r.Dy() < 100 && !r.Empty() {
			partial++
		}
	}
	if partial == 0 {
		t.Errorf("no partial repaints: %v", rects)
	}
}

func TestAnimatedGIFLoopsAndPausesWhenHidden(t *testing.T) {
	// loop forever, 20ms per frame
	s := animServer(t, map[string][]byte{"/a.gif": testGIF(t, []color.RGBA{red, green}, 2, 0)},
		`<body style="margin:0"><img id=a src="/a.gif"></body>`)
	tp := newTestPage(t, false)
	tp.load(s.URL + "/")
	plays := func() (n int, cur int) {
		tp.do(func(d *Doc) {
			if len(d.ds.anims) == 1 {
				n, cur = d.ds.anims[0].anim.plays, d.ds.anims[0].anim.cur
			}
		})
		return
	}
	tp.waitFor("looping", func(d *Doc) bool { return len(d.ds.anims) == 1 && d.ds.anims[0].anim.plays >= 3 })
	tp.SetVisible(false)
	time.Sleep(30 * time.Millisecond)
	p1, c1 := plays()
	time.Sleep(200 * time.Millisecond)
	p2, c2 := plays()
	if p1 != p2 || c1 != c2 {
		t.Errorf("animation advanced while hidden: %d/%d -> %d/%d", p1, c1, p2, c2)
	}
	tp.do(func(d *Doc) {
		if _, ok := d.ds.nextAnimation(); ok {
			t.Errorf("frame timer armed while hidden")
		}
	})
	tp.SetVisible(true)
	tp.waitFor("resumed", func(d *Doc) bool { return d.ds.anims[0].anim.plays > p2+1 })
}
