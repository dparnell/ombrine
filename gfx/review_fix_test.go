package gfx

import (
	"image"
	"image/color"
	"testing"
	"time"

	"browser/internal/geom"
)

func TestHugeShadowBlurNoPanic(t *testing.T) {
	c := NewCanvas(image.NewRGBA(image.Rect(0, 0, 64, 64)))
	c.SetShadow(Shadow{OffsetX: 1e300, OffsetY: -1e300, Blur: 1e7, Color: color.NRGBA{0, 0, 0, 255}})
	p := NewPath()
	p.Rect(10, 10, 20, 20)
	c.Fill(p, NonZero, Solid(color.NRGBA{255, 0, 0, 255}))
}

func TestToRGBAUnbounded(t *testing.T) {
	if r := ToRGBA(image.NewUniform(color.White)); !r.Bounds().Empty() {
		t.Fatalf("expected empty image for unbounded source, got %v", r.Bounds())
	}
}

func TestStrokeExtremeScaleIsFast(t *testing.T) {
	c := NewCanvas(image.NewRGBA(image.Rect(0, 0, 64, 64)))
	c.SetTransform(geom.Scale(1e12, 1))
	p := NewPath()
	p.Circle(0, 32, 20)
	start := time.Now()
	c.Stroke(p, StrokeStyle{Width: 2, MiterLimit: 10}, Solid(color.NRGBA{0, 0, 0, 255}))
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("stroke under extreme scale took %v", d)
	}
}
