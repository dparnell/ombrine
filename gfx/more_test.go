package gfx

import (
	"image"
	"image/color"
	"math"
	"testing"

	"browser/internal/geom"
)

func TestNonScalingStroke(t *testing.T) {
	c, img := newCanvas(40, 40)
	c.SetTransform(geom.Scale(1, 4))
	p := &Path{}
	p.MoveTo(5, 5.125)
	p.LineTo(35, 5.125)
	c.Stroke(p, StrokeStyle{Width: 2, NonScaling: true}, black)
	if got := colSum(img, 20); math.Abs(got-2) > 0.02 {
		t.Errorf("non-scaling width %.3f", got)
	}
}

func TestMiterClip(t *testing.T) {
	// sharp angle: miter exceeds limit → bevel vs clipped miter
	draw := func(j LineJoin) *image.RGBA {
		c, img := newCanvas(60, 60)
		p := &Path{}
		p.MoveTo(10, 50)
		p.LineTo(30, 10)
		p.LineTo(50, 50)
		c.Stroke(p, StrokeStyle{Width: 8, Join: j, MiterLimit: 2}, black)
		return img
	}
	b, m := draw(BevelJoin), draw(MiterClipJoin)
	ink := func(img *image.RGBA) (s float64) {
		for i := 3; i < len(img.Pix); i += 4 {
			s += float64(img.Pix[i])
		}
		return
	}
	if !(ink(m) > ink(b)) {
		t.Errorf("miter-clip should add ink beyond bevel: %v vs %v", ink(m), ink(b))
	}
	// clipped tip must not reach the full miter point (≈ y 10 - 4/sin(θ/2))
	if a := px(m, 30, 0)[3]; a != 0 {
		t.Errorf("miter-clip too long: %d", a)
	}
}

func TestPatternRepeatModes(t *testing.T) {
	tile := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range tile.Pix {
		tile.Pix[i] = 255
	}
	for _, tc := range []struct {
		r          RepeatMode
		farX, farY uint8
		farXY      uint8
	}{{Repeat, 255, 255, 255}, {RepeatX, 255, 0, 0}, {RepeatY, 0, 255, 0}, {NoRepeat, 0, 0, 0}} {
		c, img := newCanvas(10, 10)
		pat := NewPattern(tile, tc.r)
		pat.Filter = FilterNearest
		c.FillRect(geom.RectXYWH(0, 0, 10, 10), pat)
		if px(img, 0, 0)[3] != 255 || px(img, 7, 0)[3] != tc.farX || px(img, 0, 7)[3] != tc.farY || px(img, 7, 7)[3] != tc.farXY {
			t.Errorf("repeat %v: %v %v %v", tc.r, px(img, 7, 0), px(img, 0, 7), px(img, 7, 7))
		}
	}
}

func TestClearRectAndSmoothingState(t *testing.T) {
	c, img := newCanvas(10, 10)
	c.FillRect(geom.RectXYWH(0, 0, 10, 10), red)
	c.SetGlobalAlpha(0.2)
	c.SetCompositeOp(Lighter)
	c.ClearRect(geom.RectXYWH(2, 2, 3, 3))
	if px(img, 3, 3)[3] != 0 || px(img, 6, 6)[3] != 255 {
		t.Errorf("clearRect")
	}
	c.Save()
	c.SetImageSmoothing(false, FilterBilinear)
	c.Restore()
	if en, _ := c.ImageSmoothing(); !en {
		t.Errorf("smoothing not restored")
	}
}

func TestLayerBlendAndNestedClip(t *testing.T) {
	c, img := newCanvas(10, 10)
	c.FillRect(geom.RectXYWH(0, 0, 10, 10), color.NRGBA{128, 128, 128, 255})
	c.PushLayerWith(LayerOptions{Opacity: 1, Op: Multiply})
	c.FillRect(geom.RectXYWH(0, 0, 10, 10), color.NRGBA{255, 0, 0, 255})
	c.PopLayer()
	if p := px(img, 5, 5); !near(int(p[0]), 128, 1) || p[1] != 0 {
		t.Errorf("multiply layer %v", p)
	}
	// AA clip around a layer must be applied once, not squared
	c2, img2 := newCanvas(4, 4)
	c2.ClipRect(geom.RectXYWH(0, 0, 1.5, 4))
	c2.PushLayer(1)
	c2.FillRect(geom.RectXYWH(0, 0, 4, 4), black)
	c2.PopLayer()
	if a := px(img2, 1, 1)[3]; !near(int(a), 128, 1) {
		t.Errorf("layer clip applied twice? alpha %d", a)
	}
	// unbalanced pops/restores are harmless
	c2.PopLayer()
	c2.Restore()
	for i := 0; i < maxSaveDepth+10; i++ {
		c2.Save()
	}
	for i := 0; i < maxSaveDepth+20; i++ {
		c2.Restore()
	}
	if c2.SaveDepth() != 0 {
		t.Errorf("save depth %d", c2.SaveDepth())
	}
}

func TestPathUtilities(t *testing.T) {
	p := &Path{}
	p.MoveTo(0, 0)
	p.LineTo(10, 0)
	p.LineTo(10, 10)
	if l := p.Length(0); math.Abs(l-20) > 1e-9 {
		t.Errorf("length %v", l)
	}
	pt, ang, ok := p.PointAtLength(15, 0)
	if !ok || math.Abs(pt.X-10) > 1e-9 || math.Abs(pt.Y-5) > 1e-9 || math.Abs(ang-math.Pi/2) > 1e-9 {
		t.Errorf("point at length %v %v", pt, ang)
	}
	r := p.Reversed()
	if pts := r.Points(); len(pts) != 3 || pts[0] != (geom.Point{X: 10, Y: 10}) || pts[2] != (geom.Point{}) {
		t.Errorf("reversed %v", r.Points())
	}
	c := &Path{}
	c.Circle(0, 0, 10)
	if l := c.Length(0.001); math.Abs(l-2*math.Pi*10) > 0.05 {
		t.Errorf("circle length %v", l)
	}
	polys, closed := c.Flatten(0.1)
	if len(polys) != 1 || !closed[0] {
		t.Errorf("flatten")
	}
	// close then lineTo starts a new subpath at the start point
	q := &Path{}
	q.MoveTo(1, 1)
	q.LineTo(5, 1)
	q.Close()
	q.LineTo(1, 5)
	if q.SubpathCount() != 2 {
		t.Errorf("subpaths %d", q.SubpathCount())
	}
	// Bounds uses curve extrema, not control points
	b := &Path{}
	b.MoveTo(0, 0)
	b.CubicTo(0, 10, 10, 10, 10, 0)
	if bb := b.Bounds(); math.Abs(bb.Max.Y-7.5) > 1e-9 {
		t.Errorf("cubic bounds %v", bb)
	}
}

func TestFillMaskAndRasterizeMask(t *testing.T) {
	p := &Path{}
	p.Rect(2, 2, 4, 4)
	m := RasterizeMask(p, geom.Identity, NonZero, image.Rect(0, 0, 8, 8))
	if m.Pix[m.PixOffset(3, 3)] != 255 || m.Pix[m.PixOffset(7, 7)] != 0 {
		t.Errorf("rasterize mask")
	}
	c, img := newCanvas(20, 20)
	c.FillMask(m, 10, 10, red)
	if px(img, 13, 13) != [4]uint8{255, 0, 0, 255} || px(img, 3, 3)[3] != 0 {
		t.Errorf("fill mask offset")
	}
}
