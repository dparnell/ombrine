package gfx

import (
	"image"
	"image/color"
	"math"
	"testing"

	"browser/internal/geom"
)

func newCanvas(w, h int) (*Canvas, *image.RGBA) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	return NewCanvas(img), img
}

func px(img *image.RGBA, x, y int) [4]uint8 {
	o := img.PixOffset(x, y)
	return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
}

func near(a, b, tol int) bool { return a-b <= tol && b-a <= tol }

var black = color.NRGBA{0, 0, 0, 255}
var red = color.NRGBA{255, 0, 0, 255}
var blue = color.NRGBA{0, 0, 255, 255}

func TestHalfCoveredPixel(t *testing.T) {
	c, img := newCanvas(4, 4)
	p := &Path{}
	p.Rect(0.5, 0, 3, 4) // pixel 0: half covered, 1..2 full, 3: half
	c.Fill(p, NonZero, black)
	for y := 0; y < 4; y++ {
		if a := px(img, 0, y)[3]; !near(int(a), 128, 1) {
			t.Fatalf("pixel (0,%d) alpha %d, want ~128", y, a)
		}
		if a := px(img, 1, y)[3]; a != 255 {
			t.Fatalf("pixel (1,%d) alpha %d, want 255", y, a)
		}
		if a := px(img, 3, y)[3]; !near(int(a), 128, 1) {
			t.Fatalf("pixel (3,%d) alpha %d, want ~128", y, a)
		}
	}
	// diagonal: triangle covering half of a pixel
	c2, img2 := newCanvas(2, 2)
	q := &Path{}
	q.MoveTo(0, 0)
	q.LineTo(1, 0)
	q.LineTo(0, 1)
	q.Close()
	c2.Fill(q, NonZero, black)
	if a := px(img2, 0, 0)[3]; !near(int(a), 128, 1) {
		t.Fatalf("diagonal half pixel alpha %d", a)
	}
	// FillRect analytic path
	c3, img3 := newCanvas(4, 4)
	c3.FillRect(geom.RectXYWH(0.25, 0.5, 1, 1), black)
	// pixel (0,0): x overlap .75, y .5 → .375
	if a := px(img3, 0, 0)[3]; !near(int(a), 96, 1) {
		t.Fatalf("fillrect partial alpha %d want ~96", a)
	}
}

func TestCoverageSumsToArea(t *testing.T) {
	// A circle of radius 20: total coverage ≈ πr².
	c, img := newCanvas(64, 64)
	p := &Path{}
	p.Circle(32.3, 31.7, 20)
	c.Fill(p, NonZero, black)
	sum := 0.0
	for i := 3; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i]) / 255
	}
	want := math.Pi * 400
	if math.Abs(sum-want)/want > 0.002 {
		t.Fatalf("circle area %.2f want %.2f", sum, want)
	}
}

func star() *Path {
	p := &Path{}
	cx, cy, r := 50.0, 50.0, 40.0
	for i := 0; i < 5; i++ {
		a := -math.Pi/2 + float64(i)*4*math.Pi/5
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return p
}

func TestFillRulesStar(t *testing.T) {
	for _, tc := range []struct {
		rule   FillRule
		center uint8
	}{{NonZero, 255}, {EvenOdd, 0}} {
		c, img := newCanvas(100, 100)
		c.Fill(star(), tc.rule, black)
		if a := px(img, 50, 52)[3]; a != tc.center {
			t.Errorf("rule %v center alpha %d want %d", tc.rule, a, tc.center)
		}
		// a star point is filled under both rules
		if a := px(img, 50, 15)[3]; a != 255 {
			t.Errorf("rule %v tip alpha %d", tc.rule, a)
		}
		if a := px(img, 2, 2)[3]; a != 0 {
			t.Errorf("outside alpha %d", a)
		}
		// Contains agrees
		if got := star().Contains(geom.Pt(50, 52), tc.rule); got != (tc.center == 255) {
			t.Errorf("Contains rule %v = %v", tc.rule, got)
		}
	}
}

func TestEvenOddOverlap(t *testing.T) {
	c, img := newCanvas(20, 20)
	p := &Path{}
	p.Rect(2, 2, 10, 10)
	p.Rect(6, 6, 10, 10)
	c.Fill(p, EvenOdd, black)
	if a := px(img, 8, 8)[3]; a != 0 {
		t.Fatalf("overlap alpha %d", a)
	}
	if a := px(img, 3, 3)[3]; a != 255 {
		t.Fatalf("single alpha %d", a)
	}
	c2, img2 := newCanvas(20, 20)
	c2.Fill(p, NonZero, black)
	if a := px(img2, 8, 8)[3]; a != 255 {
		t.Fatalf("nonzero overlap alpha %d", a)
	}
}

func colSum(img *image.RGBA, x int) float64 {
	s := 0.0
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		s += float64(px(img, x, y)[3]) / 255
	}
	return s
}

func TestStrokeWidth(t *testing.T) {
	for _, w := range []float64{1, 2.5, 7} {
		c, img := newCanvas(40, 40)
		p := &Path{}
		p.MoveTo(5, 20.3)
		p.LineTo(35, 20.3)
		c.Stroke(p, StrokeStyle{Width: w}, black)
		if got := colSum(img, 20); math.Abs(got-w) > 0.02 {
			t.Errorf("width %v: column coverage %.3f", w, got)
		}
		// butt caps: nothing left of x=5
		if a := px(img, 3, 20)[3]; a != 0 {
			t.Errorf("butt cap leaked: %d", a)
		}
	}
	// square cap extends by w/2
	c, img := newCanvas(40, 40)
	p := &Path{}
	p.MoveTo(10, 20)
	p.LineTo(30, 20)
	c.Stroke(p, StrokeStyle{Width: 8, Cap: SquareCap}, black)
	if a := px(img, 7, 20)[3]; a != 255 {
		t.Errorf("square cap missing: %d", a)
	}
	if a := px(img, 5, 20)[3]; a != 0 {
		t.Errorf("square cap too long: %d", a)
	}
	// non-uniform transform: horizontal line scaled 3x vertically gets 3x width
	c2, img2 := newCanvas(40, 40)
	c2.SetTransform(geom.Scale(1, 3))
	q := &Path{}
	q.MoveTo(5, 6.5)
	q.LineTo(35, 6.5)
	c2.Stroke(q, StrokeStyle{Width: 2}, black)
	if got := colSum(img2, 20); math.Abs(got-6) > 0.05 {
		t.Errorf("scaled stroke coverage %.3f want 6", got)
	}
}

func TestStrokeJoinsAndDots(t *testing.T) {
	// round cap on zero-length subpath draws a dot of area πr²
	c, img := newCanvas(30, 30)
	p := &Path{}
	p.MoveTo(15, 15)
	p.LineTo(15, 15)
	c.Stroke(p, StrokeStyle{Width: 10, Cap: RoundCap}, black)
	sum := 0.0
	for i := 3; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i]) / 255
	}
	if math.Abs(sum-math.Pi*25)/(math.Pi*25) > 0.02 {
		t.Errorf("dot area %.2f", sum)
	}
	// miter join on a right angle fills the corner; bevel does not
	for _, tc := range []struct {
		join LineJoin
		want uint8
	}{{MiterJoin, 255}, {BevelJoin, 0}, {RoundJoin, 0}} {
		c, img := newCanvas(40, 40)
		q := &Path{}
		q.MoveTo(5, 10)
		q.LineTo(30, 10)
		q.LineTo(30, 35)
		c.Stroke(q, StrokeStyle{Width: 10, Join: tc.join}, black)
		if a := px(img, 34, 5)[3]; a != tc.want {
			t.Errorf("join %v corner alpha %d want %d", tc.join, a, tc.want)
		}
		if a := px(img, 30, 10)[3]; a != 255 {
			t.Errorf("join %v vertex alpha %d", tc.join, a)
		}
	}
	// a stroked closed path with alpha shows no double-blending at joins
	c3, img3 := newCanvas(60, 60)
	r := &Path{}
	r.Rect(10, 10, 40, 40)
	c3.Stroke(r, StrokeStyle{Width: 6, Join: MiterJoin}, color.NRGBA{0, 0, 0, 128})
	a1, a2 := px(img3, 30, 10)[3], px(img3, 10, 10)[3]
	if a1 != a2 || !near(int(a1), 128, 1) {
		t.Errorf("alpha stroke uneven: edge %d corner %d", a1, a2)
	}
}

func TestDashes(t *testing.T) {
	c, img := newCanvas(100, 10)
	p := &Path{}
	p.MoveTo(0, 5)
	p.LineTo(100, 5)
	c.Stroke(p, StrokeStyle{Width: 2, Dash: []float64{10, 10}, DashOffset: 5}, black)
	// with offset 5: on [0,5), off [5,15), on [15,25), ...
	for x, want := range map[int]uint8{2: 255, 10: 0, 20: 255, 30: 0, 40: 255} {
		if a := px(img, x, 5)[3]; a != want {
			t.Errorf("dash x=%d alpha %d want %d", x, a, want)
		}
	}
	// odd-length dash arrays repeat: [5] == [5,5]
	c2, img2 := newCanvas(100, 10)
	c2.Stroke(p, StrokeStyle{Width: 2, Dash: []float64{5}}, black)
	if a := px(img2, 7, 5)[3]; a != 0 {
		t.Errorf("odd dash: %d", a)
	}
	if a := px(img2, 12, 5)[3]; a != 255 {
		t.Errorf("odd dash on: %d", a)
	}
}

func TestGradientEndpoints(t *testing.T) {
	c, img := newCanvas(101, 4)
	g := NewLinearGradient(0.5, 0, 100.5, 0)
	g.AddColorStop(0, red)
	g.AddColorStop(1, blue)
	c.FillRect(geom.RectXYWH(0, 0, 101, 4), g)
	if p := px(img, 0, 1); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("start %v", p)
	}
	if p := px(img, 100, 1); p != [4]uint8{0, 0, 255, 255} {
		t.Errorf("end %v", p)
	}
	if p := px(img, 50, 1); !near(int(p[0]), 128, 2) || !near(int(p[2]), 128, 2) {
		t.Errorf("mid %v", p)
	}
	// repeat / reflect
	for _, tc := range []struct {
		s    Spread
		want [4]uint8
	}{{SpreadPad, [4]uint8{0, 0, 255, 255}}, {SpreadRepeat, [4]uint8{255, 0, 0, 255}}, {SpreadReflect, [4]uint8{0, 0, 255, 255}}} {
		c, img := newCanvas(30, 1)
		g := NewLinearGradient(0, 0, 10, 0)
		g.AddColorStop(0, red)
		g.AddColorStop(1, blue)
		g.Spread = tc.s
		c.FillRect(geom.RectXYWH(0, 0, 30, 1), g)
		got := px(img, 10, 0) // t = 1.05 → repeat: ~0.05 (red-ish), reflect: 0.95 (blue-ish)
		if !near(int(got[0]), int(tc.want[0]), 30) || !near(int(got[2]), int(tc.want[2]), 30) {
			t.Errorf("spread %v: %v", tc.s, got)
		}
	}
	// radial: center = first stop, outside = last
	c2, img2 := newCanvas(41, 41)
	rg := NewRadialGradient(20.5, 20.5, 0, 20.5, 20.5, 20)
	rg.AddColorStop(0, red)
	rg.AddColorStop(1, blue)
	c2.FillRect(geom.RectXYWH(0, 0, 41, 41), rg)
	if p := px(img2, 20, 20); p[0] < 250 {
		t.Errorf("radial center %v", p)
	}
	if p := px(img2, 0, 0); p != [4]uint8{0, 0, 255, 255} {
		t.Errorf("radial outside %v", p)
	}
	// focal circle outside the end circle: cone, pixels behind are transparent
	c3, img3 := newCanvas(100, 40)
	rg2 := NewRadialGradient(10, 20, 5, 60, 20, 15)
	rg2.AddColorStop(0, red)
	rg2.AddColorStop(1, blue)
	c3.FillRect(geom.RectXYWH(0, 0, 100, 40), rg2)
	if p := px(img3, 2, 1); p[3] != 0 {
		t.Errorf("behind-cone pixel should be transparent: %v", p)
	}
	if p := px(img3, 60, 20); p[3] != 255 {
		t.Errorf("inside cone %v", p)
	}
	// conic: angle 0 = red at +x
	c4, img4 := newCanvas(41, 41)
	cg := NewConicGradient(0, 20.5, 20.5)
	cg.AddColorStop(0, red)
	cg.AddColorStop(1, blue)
	c4.FillRect(geom.RectXYWH(0, 0, 41, 41), cg)
	if p := px(img4, 39, 21); p[0] < 240 {
		t.Errorf("conic start %v", p)
	}
	if p := px(img4, 20, 39); !near(int(p[0]), 191, 8) { // quarter turn clockwise (y-down) → t=.25
		t.Errorf("conic quarter %v", p)
	}
}

// Truth tables on a single pixel: dst = half-transparent blue, src = opaque
// red covering the pixel fully.
func TestCompositeTruthTable(t *testing.T) {
	d := [4]uint8{0, 0, 128, 128} // premul blue @ 50%
	cases := map[CompositeOp][4]uint8{
		SourceOver:      {255, 0, 0, 255},
		SourceIn:        {128, 0, 0, 128},
		SourceOut:       {127, 0, 0, 127},
		SourceAtop:      {128, 0, 0, 128},
		DestinationOver: {127, 0, 128, 255},
		DestinationIn:   {0, 0, 128, 128},
		DestinationOut:  {0, 0, 0, 0},
		DestinationAtop: {127, 0, 128, 255},
		Lighter:         {255, 0, 128, 255},
		Copy:            {255, 0, 0, 255},
		Xor:             {127, 0, 0, 127},
		Multiply:        {127, 0, 0, 255},
		Screen:          {255, 0, 128, 255},
		Difference:      {255, 0, 128, 255},
	}
	for op, want := range cases {
		c, img := newCanvas(1, 1)
		copy(img.Pix, d[:])
		c.SetCompositeOp(op)
		c.FillRect(geom.RectXYWH(0, 0, 1, 1), red)
		got := px(img, 0, 0)
		for k := 0; k < 4; k++ {
			if !near(int(got[k]), int(want[k]), 1) {
				t.Errorf("%v: got %v want %v", op, got, want)
				break
			}
		}
	}
}

func TestUnboundedOpsClearOutside(t *testing.T) {
	c, img := newCanvas(10, 10)
	c.FillRect(geom.RectXYWH(0, 0, 10, 10), blue)
	c.Save()
	c.ClipRect(geom.RectXYWH(0, 0, 5, 10))
	c.SetCompositeOp(SourceIn)
	c.FillRect(geom.RectXYWH(1, 1, 2, 2), red)
	c.Restore()
	if p := px(img, 1, 1); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("inside shape %v", p)
	}
	if p := px(img, 4, 8); p[3] != 0 {
		t.Errorf("outside shape inside clip should be cleared: %v", p)
	}
	if p := px(img, 8, 8); p != [4]uint8{0, 0, 255, 255} {
		t.Errorf("outside clip must be untouched: %v", p)
	}
	// copy
	c2, img2 := newCanvas(10, 10)
	c2.FillRect(geom.RectXYWH(0, 0, 10, 10), blue)
	c2.SetCompositeOp(Copy)
	c2.FillRect(geom.RectXYWH(0, 0, 2, 2), color.NRGBA{255, 0, 0, 128})
	if p := px(img2, 0, 0); p != [4]uint8{128, 0, 0, 128} {
		t.Errorf("copy inside %v", p)
	}
	if p := px(img2, 5, 5); p[3] != 0 {
		t.Errorf("copy outside %v", p)
	}
}

func TestClip(t *testing.T) {
	c, img := newCanvas(20, 20)
	c.Save()
	p := &Path{}
	p.Circle(10, 10, 5)
	c.ClipPath(p, NonZero)
	c.FillRect(geom.RectXYWH(0, 0, 20, 20), black)
	c.Restore()
	if a := px(img, 10, 10)[3]; a != 255 {
		t.Errorf("clip center %d", a)
	}
	if a := px(img, 1, 1)[3]; a != 0 {
		t.Errorf("clip outside %d", a)
	}
	// after restore the clip is gone
	c.FillRect(geom.RectXYWH(0, 0, 2, 2), red)
	if p := px(img, 1, 1); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("restore clip %v", p)
	}
	// nested clips intersect; pixel-aligned rect clip has hard edges
	c2, img2 := newCanvas(20, 20)
	c2.ClipRect(geom.RectXYWH(0, 0, 10, 20))
	c2.ClipRect(geom.RectXYWH(5, 0, 10, 20))
	c2.FillRect(geom.RectXYWH(0, 0, 20, 20), black)
	for x, want := range map[int]uint8{4: 0, 5: 255, 9: 255, 10: 0} {
		if a := px(img2, x, 3)[3]; a != want {
			t.Errorf("rect clip x=%d alpha %d want %d", x, a, want)
		}
	}
	// AA clip edge: half-pixel clip yields half coverage
	c3, img3 := newCanvas(4, 4)
	c3.ClipRect(geom.RectXYWH(0, 0, 1.5, 4))
	c3.FillRect(geom.RectXYWH(0, 0, 4, 4), black)
	if a := px(img3, 1, 1)[3]; !near(int(a), 128, 1) {
		t.Errorf("AA clip %d", a)
	}
}

func TestGlobalAlphaAndLayers(t *testing.T) {
	c, img := newCanvas(10, 10)
	c.SetGlobalAlpha(0.5)
	c.FillRect(geom.RectXYWH(0, 0, 10, 10), red)
	if p := px(img, 0, 0); !near(int(p[3]), 128, 1) {
		t.Errorf("global alpha %v", p)
	}
	// group opacity: two overlapping opaque rects at 50% → uniform 50%
	c2, img2 := newCanvas(10, 10)
	c2.PushLayer(0.5)
	c2.FillRect(geom.RectXYWH(0, 0, 6, 10), red)
	c2.FillRect(geom.RectXYWH(4, 0, 6, 10), red)
	c2.PopLayer()
	if a, b := px(img2, 5, 5), px(img2, 1, 5); a != b || !near(int(a[3]), 128, 1) {
		t.Errorf("layer opacity %v vs %v", a, b)
	}
	// masks
	c3, img3 := newCanvas(10, 10)
	m := image.NewAlpha(image.Rect(0, 0, 10, 10))
	for i := range m.Pix {
		if i%10 < 5 {
			m.Pix[i] = 255
		}
	}
	c3.PushMask(m)
	c3.FillRect(geom.RectXYWH(0, 0, 10, 10), red)
	c3.PopMask()
	if px(img3, 2, 2)[3] != 255 || px(img3, 7, 2)[3] != 0 {
		t.Errorf("mask failed %v %v", px(img3, 2, 2), px(img3, 7, 2))
	}
	if c3.LayerDepth() != 0 || c3.SaveDepth() != 0 {
		t.Errorf("unbalanced")
	}
}

func TestShadow(t *testing.T) {
	c, img := newCanvas(60, 60)
	c.SetShadow(Shadow{OffsetX: 20, OffsetY: 20, Blur: 0, Color: color.NRGBA{0, 0, 0, 255}})
	c.FillRect(geom.RectXYWH(5, 5, 10, 10), red)
	if p := px(img, 30, 30); p != [4]uint8{0, 0, 0, 255} {
		t.Errorf("hard shadow %v", p)
	}
	if p := px(img, 10, 10); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("shape over shadow %v", p)
	}
	c2, img2 := newCanvas(60, 60)
	c2.SetShadow(Shadow{OffsetX: 0, OffsetY: 0, Blur: 8, Color: color.NRGBA{0, 0, 0, 255}})
	c2.FillRect(geom.RectXYWH(20, 20, 20, 20), color.NRGBA{255, 0, 0, 255})
	if p := px(img2, 17, 30); p[3] == 0 || p[3] == 255 {
		t.Errorf("blurred shadow edge %v", p)
	}
}

func TestDrawImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	copy(src.Pix, []uint8{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255, 255, 255, 255, 255})
	c, img := newCanvas(8, 8)
	c.DrawImage(src, geom.RectXYWH(0, 0, 2, 2), geom.RectXYWH(0, 0, 8, 8), false)
	if p := px(img, 1, 1); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("nearest TL %v", p)
	}
	if p := px(img, 6, 6); p != [4]uint8{255, 255, 255, 255} {
		t.Errorf("nearest BR %v", p)
	}
	// integer blit fast path with source rect
	c2, img2 := newCanvas(4, 4)
	c2.DrawImage(src, geom.RectXYWH(1, 1, 1, 1), geom.RectXYWH(2, 2, 1, 1), true)
	if p := px(img2, 2, 2); p != [4]uint8{255, 255, 255, 255} {
		t.Errorf("blit %v", p)
	}
	if p := px(img2, 3, 3); p[3] != 0 {
		t.Errorf("blit spill %v", p)
	}
	// smoothing: bilinear upscale center is a blend, edges clamp (no fade)
	c3, img3 := newCanvas(8, 8)
	c3.DrawImage(src, geom.RectXYWH(0, 0, 2, 2), geom.RectXYWH(0, 0, 8, 8), true)
	if p := px(img3, 0, 0); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("bilinear corner %v", p)
	}
	if p := px(img3, 3, 0); p[3] != 255 || p[0] == 255 {
		t.Errorf("bilinear mid %v", p)
	}
}

func TestDegenerateInput(t *testing.T) {
	c, _ := newCanvas(10, 10)
	p := &Path{}
	p.MoveTo(math.NaN(), 0)
	p.LineTo(1e300, 1e300)
	p.LineTo(-1e300, 5)
	p.CubicTo(1e20, -1e20, 5, 5, 3, math.Inf(1))
	p.Close()
	c.Fill(p, NonZero, black)
	c.Stroke(p, StrokeStyle{Width: 3, Dash: []float64{1e-12, 1e-12}}, black)
	c.SetTransform(geom.Matrix{A: math.NaN(), D: 1})
	c.Fill(star(), NonZero, black)
	c.SetTransform(geom.Matrix{})
	c.Fill(star(), NonZero, black)
	c.Stroke(star(), StrokeStyle{Width: 1}, black)
	// huge coordinates that still cross the canvas render a correct band
	c2, img2 := newCanvas(10, 10)
	q := &Path{}
	q.MoveTo(-1e9, 2)
	q.LineTo(1e9, 2)
	q.LineTo(1e9, 6)
	q.LineTo(-1e9, 6)
	q.Close()
	c2.Fill(q, NonZero, black)
	if px(img2, 5, 4)[3] != 255 || px(img2, 5, 1)[3] != 0 {
		t.Errorf("huge rect wrong")
	}
}

func TestArcs(t *testing.T) {
	// full circle via Arc has ≈ correct bounds
	p := &Path{}
	p.Arc(50, 50, 20, 0, 2*math.Pi, false)
	b := p.Bounds()
	if math.Abs(b.Min.X-30) > 0.01 || math.Abs(b.Max.Y-70) > 0.01 {
		t.Errorf("arc bounds %v", b)
	}
	// ccw half arc from 0 to π goes through the top (y < cy)
	q := &Path{}
	q.Arc(0, 0, 10, 0, math.Pi, true)
	if qb := q.Bounds(); qb.Min.Y > -9.9 || qb.Max.Y > 0.01 {
		t.Errorf("ccw arc bounds %v", qb)
	}
	// SVG arc: semicircle from (0,0) to (20,0), sweep=1 is clockwise on a
	// y-down screen, so it passes through the top (y = -10).
	s := &Path{}
	s.MoveTo(0, 0)
	s.ArcToSVG(10, 10, 0, false, true, 20, 0)
	if sb := s.Bounds(); math.Abs(sb.Min.Y+10) > 0.01 || sb.Max.Y > 0.01 {
		t.Errorf("svg arc bounds %v", sb)
	}
	// radii too small get scaled up
	s2 := &Path{}
	s2.MoveTo(0, 0)
	s2.ArcToSVG(1, 1, 0, false, false, 20, 0)
	if sb := s2.Bounds(); math.Abs(sb.Max.Y-10) > 0.01 {
		t.Errorf("svg arc scaled bounds %v", sb)
	}
	// arcTo makes a rounded corner tangent to both lines
	a := &Path{}
	a.MoveTo(0, 0)
	a.ArcTo(10, 0, 10, 10, 5)
	cp, _ := a.CurrentPoint()
	if math.Abs(cp.X-10) > 1e-9 || math.Abs(cp.Y-5) > 1e-9 {
		t.Errorf("arcTo end %v", cp)
	}
	// round rect normalization
	rr := &Path{}
	rr.RoundRect(0, 0, 10, 10, UniformRadii(20))
	if !rr.Contains(geom.Pt(5, 5), NonZero) || rr.Contains(geom.Pt(0.5, 0.5), NonZero) {
		t.Errorf("roundrect")
	}
}

func TestStrokeContainment(t *testing.T) {
	p := &Path{}
	p.MoveTo(10, 10)
	p.LineTo(50, 10)
	sp := StrokeToPath(p, StrokeStyle{Width: 4}, 0.1)
	if !sp.Contains(geom.Pt(30, 11.5), NonZero) || sp.Contains(geom.Pt(30, 12.5), NonZero) {
		t.Errorf("stroke contains")
	}
}
