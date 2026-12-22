package canvas

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// 2d.imageData.create.*
func TestCreateImageData(t *testing.T) {
	c := newCtx(100, 50)
	id, err := c.CreateImageData(10, 20)
	if err != nil || id.Width != 10 || id.Height != 20 || len(id.Data) != 800 {
		t.Fatalf("create: %v %+v", err, id)
	}
	for _, v := range id.Data {
		if v != 0 {
			t.Fatal("not transparent black")
		}
	}
	id, err = c.CreateImageData(-10, -20)
	if err != nil || id.Width != 10 || id.Height != 20 {
		t.Fatal("negative sizes use magnitude")
	}
	_, err = c.CreateImageData(0, 10)
	assertErrName(t, err, "IndexSizeError")
	_, err = c.CreateImageData(10, 0)
	assertErrName(t, err, "IndexSizeError")
	id2, err := c.CreateImageDataFrom(id)
	if err != nil || id2.Width != 10 || id2.Height != 20 {
		t.Fatal("createImageData(imagedata)")
	}
	_, err = c.CreateImageData(1<<20, 1<<20)
	assertErrName(t, err, "RangeError")
	_, err = NewImageDataFromBytes(make([]uint8, 7), 1, 0)
	assertErrName(t, err, "InvalidStateError")
	_, err = NewImageDataFromBytes(make([]uint8, 24), 4, 0)
	assertErrName(t, err, "IndexSizeError")
	_, err = NewImageDataFromBytes(make([]uint8, 24), 2, 2)
	assertErrName(t, err, "IndexSizeError")
	id, err = NewImageDataFromBytes(make([]uint8, 24), 2, 0)
	if err != nil || id.Height != 3 {
		t.Fatal("derived height")
	}
}

// 2d.imageData.get.*
func TestGetImageData(t *testing.T) {
	c := newCtx(100, 50)
	_, err := c.GetImageData(1, 1, 0, 10)
	assertErrName(t, err, "IndexSizeError")
	_, err = c.GetImageData(1, 1, 10, 0)
	assertErrName(t, err, "IndexSizeError")

	// source.negative: negative sizes extend left/up
	c.SetFillStyleString("#000")
	c.FillRect(0, 0, 100, 50)
	c.SetFillStyleString("#fff")
	c.FillRect(20, 10, 60, 10)
	id1, _ := c.GetImageData(85, 25, -10, -10)
	if id1.Width != 10 || id1.Height != 10 {
		t.Fatal("size")
	}
	if id1.Data[0] != 255 || id1.Data[len(id1.Data)-4] != 0 {
		t.Errorf("negative: %v %v", id1.Data[:4], id1.Data[len(id1.Data)-4:])
	}
	// outside: transparent black
	id, _ := c.GetImageData(-10, -10, 20, 20)
	if id.Data[3] != 0 || id.Data[(15*20+15)*4+3] != 255 {
		t.Errorf("outside pixels")
	}
	id, _ = c.GetImageData(1<<30, 1<<30, 2, 2)
	if id.Data[3] != 0 {
		t.Error("far outside")
	}
	// unaffected by transform/clip
	c.Translate(50, 50)
	id, _ = c.GetImageData(0, 0, 1, 1)
	if id.Data[3] != 255 {
		t.Error("transform affected getImageData")
	}
	// 2d.imageData.get.nonpremul
	c = newCtx(100, 50)
	c.SetFillStyleString("rgba(255, 255, 255, 0.5)")
	c.FillRect(0, 0, 100, 50)
	p := px(c, 50, 25)
	if math.Abs(float64(p[0]-255)) > 2 || math.Abs(float64(p[3]-128)) > 2 {
		t.Errorf("nonpremul %v", p)
	}
	// get.order.rgb
	c = newCtx(100, 50)
	c.SetFillStyleString("#48c")
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 0, 0, 0x44, 0x88, 0xcc, 255, 0)
}

// 2d.imageData.put.*
func TestPutImageData(t *testing.T) {
	// put.unchanged: opaque round trip is exact
	c := newCtx(100, 50)
	id, _ := c.GetImageData(0, 0, 100, 50)
	i := 0
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			id.Data[i] = uint8((x * 4) % 255)
			id.Data[i+1] = uint8((y * 8) % 255)
			id.Data[i+2] = uint8((x + y) % 255)
			id.Data[i+3] = 255
			i += 4
		}
	}
	c.PutImageData(id, 0, 0)
	id2, _ := c.GetImageData(0, 0, 100, 50)
	for k := range id.Data {
		if id.Data[k] != id2.Data[k] {
			t.Fatalf("round trip differs at %d: %d vs %d", k, id.Data[k], id2.Data[k])
		}
	}

	// put.alpha: semi-transparent values round trip within ±1 for alpha 128+
	c = newCtx(10, 10)
	id, _ = c.CreateImageData(1, 1)
	id.Data[0], id.Data[1], id.Data[2], id.Data[3] = 200, 100, 50, 128
	c.PutImageData(id, 0, 0)
	assertPixel(t, c, 0, 0, 200, 100, 50, 128, 1)

	// put ignores globalAlpha, compositing, shadows, clip, transform
	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	g := newCtx(100, 50)
	g.SetFillStyleString("#0f0")
	g.FillRect(0, 0, 100, 50)
	gid, _ := g.GetImageData(0, 0, 100, 50)
	c.SetGlobalAlpha(0.1)
	c.SetGlobalCompositeOperation("destination-atop")
	c.SetShadowColor("#f00")
	c.SetShadowBlur(1)
	c.Translate(50, 0)
	c.Rect(0, 0, 1, 1)
	c.Clip(NonZero)
	c.PutImageData(gid, 0, 0)
	assertGreen(t, c, [2]int{1, 1}, [2]int{50, 25}, [2]int{98, 48})

	// dirty rectangles
	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	// dirty.zero: nothing
	c.PutImageDataDirty(gid, 0, 0, 0, 0, 0, 0)
	assertPixel(t, c, 50, 25, 255, 0, 0, 255, 0)
	// dirty.negative: (dirtyX=40, dirtyY=20, w=-20, h=-20) → (20..40, 0..20)
	c.PutImageDataDirty(gid, 0, 0, 40, 20, -20, -20)
	assertGreen(t, c, [2]int{21, 1}, [2]int{39, 19})
	assertPixel(t, c, 41, 10, 255, 0, 0, 255, 0)
	assertPixel(t, c, 30, 21, 255, 0, 0, 255, 0)
	// dirty.outside: clamps to the ImageData
	c.PutImageDataDirty(gid, 100, 20, -20, -20, 50, 50) // dx=100: off-canvas
	c.PutImageDataDirty(gid, 0, 0, -20, -20, 40, 40)    // → (0..20, 0..20)
	assertGreen(t, c, [2]int{0, 0}, [2]int{19, 19})
	assertPixel(t, c, 19, 21, 255, 0, 0, 255, 0)
	// dirty.rect1: dx/dy offset + dirty rect
	c.PutImageDataDirty(gid, 10, 10, 40, 20, 10, 10) // writes canvas (50..60, 30..40)
	assertGreen(t, c, [2]int{50, 30}, [2]int{59, 39})
	assertPixel(t, c, 60, 30, 255, 0, 0, 255, 0)
	// huge offsets do not overflow
	c.PutImageDataDirty(gid, math.MaxInt32, math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32, math.MinInt32)
	if err := c.PutImageData(gid, math.MinInt32, math.MinInt32); err != nil {
		t.Error(err)
	}
	// put.wrongtype analog
	if err := c.PutImageData(nil, 0, 0); err == nil {
		t.Error("nil imagedata")
	}
	// modified ImageData after put does not affect canvas
	id, _ = c.CreateImageData(1, 1)
	id.Data[1], id.Data[3] = 255, 255
	c.PutImageData(id, 0, 0)
	id.Data[0] = 255
	assertGreen(t, c, [2]int{0, 0})
}

func TestPremulConversion(t *testing.T) {
	// every opaque value round-trips; every alpha keeps unpremul ≤ 255
	for a := 1; a < 256; a++ {
		for v := 0; v < 256; v++ {
			p := premulByte(uint8(v), uint8(a))
			r, _, _ := unpremul(p, 0, 0, uint8(a))
			back := premulByte(r, uint8(a))
			if back != p {
				t.Fatalf("a=%d v=%d: premul %d → %d → %d", a, v, p, r, back)
			}
		}
	}
}

func checker(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.SetNRGBA(x, y, color.NRGBA{0, 255, 0, 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
			}
		}
	}
	return img
}

func solid(w, h int, col color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col.R, col.G, col.B, col.A
	}
	return img
}

// 2d.drawImage.*
func TestDrawImage(t *testing.T) {
	green := solid(100, 50, color.NRGBA{0, 255, 0, 255})
	// 3arg / 5arg / 9arg
	c := newCtx(100, 50)
	red(c)
	c.DrawImageAt(green, 0, 0)
	assertGreen(t, c, [2]int{0, 0}, [2]int{99, 49})
	c = newCtx(100, 50)
	red(c)
	c.DrawImageScaled(solid(10, 10, color.NRGBA{0, 255, 0, 255}), 0, 0, 100, 50)
	assertGreen(t, c, [2]int{0, 0}, [2]int{99, 49}, [2]int{50, 25})
	// 9arg.basic: take the left half only
	c = newCtx(100, 50)
	red(c)
	c.DrawImage(checker(200, 50), 0, 0, 100, 50, 0, 0, 100, 50)
	assertGreen(t, c, [2]int{0, 0}, [2]int{99, 49})

	// negativesource / negativedest / negativedir: no mirroring
	c = newCtx(100, 50)
	red(c)
	c.DrawImage(checker(200, 50), 100, 50, -100, -50, 0, 0, 100, 50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})
	c = newCtx(100, 50)
	red(c)
	c.DrawImage(checker(200, 50), 0, 0, 100, 50, 100, 50, -100, -50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})
	c = newCtx(100, 50)
	red(c)
	c.DrawImage(checker(200, 50), 100, 0, -100, 50, 100, 50, -100, -50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})

	// zero source/dest sizes draw nothing, no error
	c = newCtx(100, 50)
	if err := c.DrawImage(green, 0, 0, 0, 10, 0, 0, 100, 50); err != nil {
		t.Error(err)
	}
	c.DrawImage(green, 0, 0, 10, 10, 0, 0, 0, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// nonfinite: ignored
	c.DrawImage(green, math.NaN(), 0, 10, 10, 0, 0, 100, 50)
	c.DrawImageScaled(green, 0, 0, math.Inf(1), 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// outsidesource: source rect clipped, dest proportionally
	c = newCtx(100, 50)
	red(c)
	c.DrawImage(green, -100, 0, 200, 50, -100, 0, 200, 50) // left half of source missing
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})
	c = newCtx(100, 50)
	c.DrawImage(green, -50, 0, 100, 50, 0, 0, 100, 50) // source x -50..0 is outside → dest 0..50 empty
	assertPixel(t, c, 25, 25, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{75, 25})
	c = newCtx(100, 50)
	c.DrawImage(green, 1000, 1000, 10, 10, 0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// zerocanvas: InvalidStateError
	zero := newCtx(0, 10)
	assertErrName(t, c.DrawImageAt(zero.Bitmap(), 0, 0), "InvalidStateError")

	// self: drawing the canvas onto itself
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 50, 50)
	c.DrawImage(c.Bitmap(), 0, 0, 50, 50, 50, 0, 50, 50)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})

	// transform applies
	c = newCtx(100, 50)
	red(c)
	c.Translate(100, 50)
	c.Scale(-1, -1)
	c.DrawImageAt(green, 0, 0)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})

	// alpha source: composited
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.DrawImageScaled(solid(4, 4, color.NRGBA{255, 0, 0, 0}), 0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})

	// source with non-zero origin
	sub := checker(200, 50).SubImage(image.Rect(0, 0, 100, 50))
	off := image.NewNRGBA(image.Rect(10, 10, 110, 60))
	for y := 10; y < 60; y++ {
		for x := 10; x < 110; x++ {
			off.Set(x, y, sub.At(x-10, y-10))
		}
	}
	c = newCtx(100, 50)
	red(c)
	c.DrawImageAt(off, 0, 0)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})

	// imageSmoothingEnabled=false gives hard pixel edges when scaling up
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{0, 255, 0, 255})
	src.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})
	c = newCtx(100, 50)
	c.SetImageSmoothingEnabled(false)
	c.DrawImageScaled(src, 0, 0, 100, 50)
	assertGreen(t, c, [2]int{49, 25})
	assertPixel(t, c, 50, 25, 255, 0, 0, 255, 0)
	c = newCtx(100, 50)
	c.DrawImageScaled(src, 0, 0, 100, 50)
	p := px(c, 50, 25)
	if p[0] < 50 || p[1] < 50 {
		t.Errorf("smoothing expected blended pixel, got %v", p)
	}

	// shadows apply to drawImage
	c = newCtx(100, 50)
	red(c)
	c.SetShadowColor("#0f0")
	c.SetShadowOffsetY(50)
	c.DrawImageScaled(solid(4, 4, color.NRGBA{255, 0, 0, 255}), 0, -50, 100, 50)
	assertGreen(t, c, [2]int{50, 25})
}

func TestCreatePattern(t *testing.T) {
	c := newCtx(100, 50)
	img := solid(10, 10, color.NRGBA{0, 255, 0, 255})
	for _, rep := range []string{"", "repeat", "repeat-x", "repeat-y", "no-repeat"} {
		if _, err := c.CreatePattern(img, rep); err != nil {
			t.Errorf("%q: %v", rep, err)
		}
	}
	for _, rep := range []string{"Repeat", "repeat ", "null", "undefined", "repeatx"} {
		_, err := c.CreatePattern(img, rep)
		assertErrName(t, err, "SyntaxError")
	}
	_, err := c.CreatePattern(newCtx(0, 0).Bitmap(), "repeat")
	assertErrName(t, err, "InvalidStateError")

	// paint.repeat
	p, _ := c.CreatePattern(img, "repeat")
	red(c)
	c.SetFillStylePattern(p)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48}, [2]int{55, 25})

	// norepeat: outside tiles transparent
	c = newCtx(100, 50)
	p, _ = c.CreatePattern(img, "no-repeat")
	c.SetFillStylePattern(p)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{5, 5})
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// repeat-x
	c = newCtx(100, 50)
	p, _ = c.CreatePattern(img, "repeat-x")
	c.SetFillStylePattern(p)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{95, 5})
	assertPixel(t, c, 5, 25, 0, 0, 0, 0, 0)

	// pattern follows the transform at fill time; setTransform on the pattern
	c = newCtx(100, 50)
	p, _ = c.CreatePattern(img, "no-repeat")
	p.SetTransform(geomTranslate(50, 20))
	c.SetFillStylePattern(p)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{55, 25})
	assertPixel(t, c, 5, 5, 0, 0, 0, 0, 0)

	// snapshot: modifying the source canvas later does not change the pattern
	src := newCtx(10, 10)
	src.SetFillStyleString("#0f0")
	src.FillRect(0, 0, 10, 10)
	p, _ = c.CreatePattern(src.Bitmap(), "repeat")
	src.SetFillStyleString("#f00")
	src.FillRect(0, 0, 10, 10)
	c = newCtx(100, 50)
	c.SetFillStylePattern(p)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})

	// fillStyle getter returns the pattern
	if c.FillStyle() != any(p) {
		t.Error("getter")
	}

	// the default path with a pattern: pattern follows the CTM at fill time
	c = newCtx(100, 50)
	p, _ = c.CreatePattern(img, "no-repeat")
	c.SetFillStylePattern(p)
	c.Rect(0, 0, 100, 50)
	c.Translate(50, 20)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{55, 25})
	assertPixel(t, c, 5, 5, 0, 0, 0, 0, 0)
}

func TestPutImageDataMalformed(t *testing.T) {
	c := newCtx(10, 10)
	for _, id := range []*ImageData{
		{Width: 1 << 40, Height: 1 << 40, Data: make([]uint8, 16)},
		{Width: 3, Height: 3, Data: make([]uint8, 16)},
		{Width: -1, Height: 2, Data: make([]uint8, 16)},
		{Width: 1 << 31, Height: 1 << 31, Data: nil},
	} {
		assertErrName(t, c.PutImageData(id, 0, 0), "InvalidStateError")
	}
}
