package gfx

import (
	"image/color"
	"math"
	"testing"

	"browser/internal/geom"
)

// BenchmarkPageRects paints a 1280×800 "page": background, 400 boxes with
// borders, rounded corners and some alpha.
func BenchmarkPageRects(b *testing.B) {
	c, _ := newCanvas(1280, 800)
	for i := 0; i < b.N; i++ {
		c.FillRect(geom.RectXYWH(0, 0, 1280, 800), color.NRGBA{255, 255, 255, 255})
		for k := 0; k < 400; k++ {
			x := float64(k%20) * 64
			y := float64(k/20) * 40
			c.FillRect(geom.RectXYWH(x+2, y+2, 60, 36), color.NRGBA{uint8(k), 200, 100, 255})
			c.StrokeRect(geom.RectXYWH(x+2.5, y+2.5, 59, 35), StrokeStyle{Width: 1}, color.NRGBA{0, 0, 0, 255})
			if k%4 == 0 {
				p := &Path{}
				p.RoundRect(x+10, y+8, 40, 24, UniformRadii(6))
				c.Fill(p, NonZero, color.NRGBA{30, 30, 200, 128})
			}
		}
	}
}

func BenchmarkFillCircle(b *testing.B) {
	c, _ := newCanvas(512, 512)
	p := &Path{}
	p.Circle(256, 256, 200)
	for i := 0; i < b.N; i++ {
		c.Fill(p, NonZero, color.NRGBA{200, 0, 0, 200})
	}
}

func BenchmarkStrokeCurve(b *testing.B) {
	c, _ := newCanvas(512, 512)
	p := &Path{}
	p.MoveTo(10, 10)
	for k := 0; k < 20; k++ {
		p.CubicTo(float64(k*25), 400, float64(k*25+12), 10, float64(k*25+25), 250+100*math.Sin(float64(k)))
	}
	for i := 0; i < b.N; i++ {
		c.Stroke(p, StrokeStyle{Width: 6, Join: RoundJoin, Cap: RoundCap}, color.NRGBA{0, 0, 200, 255})
	}
}

func BenchmarkLinearGradientFullscreen(b *testing.B) {
	c, _ := newCanvas(1280, 800)
	g := NewLinearGradient(0, 0, 1280, 800)
	g.AddColorStop(0, color.NRGBA{255, 0, 0, 255})
	g.AddColorStop(1, color.NRGBA{0, 0, 255, 255})
	for i := 0; i < b.N; i++ {
		c.FillRect(geom.RectXYWH(0, 0, 1280, 800), g)
	}
}
