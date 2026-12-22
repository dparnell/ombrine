package gfx

import (
	"image/color"
	"math"
	"testing"

	"browser/gfx/internal/golden"
	"browser/internal/geom"
)

// Golden-image tests: run `go test ./gfx ./gfx/text -run Golden -update` to regenerate.

func TestGoldenShapes(t *testing.T) {
	c, img := newCanvas(200, 120)
	c.FillRect(geom.RectXYWH(0, 0, 200, 120), color.NRGBA{255, 255, 255, 255})
	c.Fill(star(), NonZero, color.NRGBA{200, 40, 40, 255})
	c.Save()
	c.Translate(95, 0)
	c.Fill(star(), EvenOdd, color.NRGBA{40, 80, 200, 255})
	c.Restore()
	p := &Path{}
	p.RoundRect(150, 70, 45, 40, CornerRadii{{X: 15, Y: 8}, {X: 4, Y: 4}, {X: 20, Y: 20}, {}})
	c.Fill(p, NonZero, color.NRGBA{40, 160, 90, 200})
	golden.Check(t, "shapes", img, 2, 4)
}

func TestGoldenStrokes(t *testing.T) {
	c, img := newCanvas(200, 140)
	c.FillRect(geom.RectXYWH(0, 0, 200, 140), color.NRGBA{255, 255, 255, 255})
	for i, j := range []LineJoin{MiterJoin, RoundJoin, BevelJoin} {
		p := &Path{}
		x := 15 + float64(i)*60
		p.MoveTo(x, 60)
		p.LineTo(x+20, 15)
		p.LineTo(x+40, 60)
		c.Stroke(p, StrokeStyle{Width: 10, Join: j, Cap: LineCap(i)}, color.NRGBA{30, 30, 30, 255})
	}
	q := &Path{}
	q.MoveTo(10, 100)
	q.CubicTo(60, 60, 120, 140, 190, 90)
	c.Stroke(q, StrokeStyle{Width: 4, Dash: []float64{12, 5, 2, 5}, Cap: RoundCap}, color.NRGBA{200, 60, 20, 255})
	c.Save()
	c.Translate(100, 120)
	c.Scale(4, 1)
	r := &Path{}
	r.Circle(0, 0, 10)
	c.Stroke(r, StrokeStyle{Width: 3}, color.NRGBA{20, 120, 200, 180})
	c.Restore()
	golden.Check(t, "strokes", img, 2, 4)
}

func TestGoldenGradients(t *testing.T) {
	c, img := newCanvas(240, 80)
	lg := NewLinearGradient(0, 0, 80, 0)
	lg.AddColorStop(0, color.NRGBA{255, 0, 0, 255})
	lg.AddColorStop(0.5, color.NRGBA{255, 255, 0, 128})
	lg.AddColorStop(1, color.NRGBA{0, 0, 255, 255})
	c.FillRect(geom.RectXYWH(0, 0, 80, 80), lg)
	rg := NewRadialGradient(100, 30, 4, 120, 40, 36)
	rg.AddColorStop(0, color.NRGBA{255, 255, 255, 255})
	rg.AddColorStop(1, color.NRGBA{0, 90, 40, 255})
	rg.Spread = SpreadReflect
	c.FillRect(geom.RectXYWH(80, 0, 80, 80), rg)
	cg := NewConicGradient(math.Pi/4, 200, 40)
	cg.AddColorStop(0, color.NRGBA{0, 0, 0, 255})
	cg.AddColorStop(1, color.NRGBA{255, 200, 0, 255})
	c.FillRect(geom.RectXYWH(160, 0, 80, 80), cg)
	golden.Check(t, "gradients", img, 2, 4)
}

func TestGoldenCompositing(t *testing.T) {
	ops := []CompositeOp{SourceOver, SourceIn, SourceOut, SourceAtop, DestinationOver, DestinationIn, DestinationOut,
		DestinationAtop, Lighter, Copy, Xor, Multiply, Screen, Overlay, Darken, Lighten, ColorDodge, ColorBurn,
		HardLight, SoftLight, Difference, Exclusion, Hue, Saturation, Color, Luminosity}
	c, img := newCanvas(9*40, 3*40)
	for i, op := range ops {
		c.Save()
		c.Translate(float64(i%9)*40, float64(i/9)*40)
		c.ClipRect(geom.RectXYWH(0, 0, 40, 40))
		g := NewLinearGradient(0, 0, 40, 0)
		g.AddColorStop(0, color.NRGBA{250, 200, 30, 255})
		g.AddColorStop(1, color.NRGBA{30, 140, 220, 200})
		c.FillRect(geom.RectXYWH(2, 2, 26, 26), g)
		c.SetCompositeOp(op)
		p := &Path{}
		p.Circle(26, 26, 12)
		c.Fill(p, NonZero, color.NRGBA{220, 40, 120, 200})
		c.Restore()
	}
	golden.Check(t, "compositing", img, 2, 8)
}

func TestGoldenClipShadow(t *testing.T) {
	c, img := newCanvas(160, 100)
	c.FillRect(geom.RectXYWH(0, 0, 160, 100), color.NRGBA{255, 255, 255, 255})
	c.Save()
	p := &Path{}
	p.Circle(50, 50, 40)
	c.ClipPath(p, NonZero)
	for i := 0; i < 10; i++ {
		c.FillRect(geom.RectXYWH(float64(i)*10, 0, 5, 100), color.NRGBA{uint8(i * 25), 80, 160, 255})
	}
	c.Restore()
	c.SetShadow(Shadow{OffsetX: 5, OffsetY: 5, Blur: 6, Color: color.NRGBA{0, 0, 0, 160}})
	c.FillRect(geom.RectXYWH(105, 20, 40, 50), color.NRGBA{240, 120, 20, 255})
	golden.Check(t, "clip_shadow", img, 2, 8)
}
