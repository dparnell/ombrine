package canvas

import (
	"math"
	"testing"
	"time"
)

// Extreme shadow and drop-shadow offsets must not overflow integer pixel math.
func TestShadowExtremeOffsets(t *testing.T) {
	for _, off := range []float64{1e300, -1e300, 1e15, -1e18, 3e9, -3e9, 1e10} {
		for _, blur := range []float64{0, 5} {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("off %g blur %g: panic %v", off, blur, r)
					}
				}()
				c := newCtx(20, 20)
				c.SetShadowColor("#000")
				c.SetShadowOffsetX(off)
				c.SetShadowOffsetY(-off)
				c.SetShadowBlur(blur)
				c.FillRect(0, 0, 10, 10)
				c.FillText("hi", 0, 10)
				c.SetGlobalCompositeOperation("copy")
				c.FillRect(0, 0, 10, 10)
				c.SetFilter("drop-shadow(1e9px 1e9px 3px red)")
				c.FillRect(0, 0, 10, 10)
			}()
		}
	}
}

// Strokes and fills under enormous zoom stay within the time budget.
func TestHugeZoomTime(t *testing.T) {
	c := newCtx(64, 48)
	c.SetFont("40px serif")
	start := time.Now()
	for _, s := range []float64{1e4, 1e7, 1e10} {
		c.ResetTransform()
		c.Scale(s, s)
		c.Translate(-10, -30)
		c.SetLineJoin("round")
		c.StrokeText("Hello, world", 0, 0)
		c.FillText("Hello, world", 0, 0)
		c.BeginPath()
		c.Arc(10, 30, 5, 0, 7, false)
		c.Stroke()
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("huge zoom took %v", d)
	}
}

func TestHugeZoomVisibleStroke(t *testing.T) {
	c := newCtx(64, 48)
	start := time.Now()
	c.Scale(1e10, 1e10)
	c.SetLineWidth(1e-9)
	c.SetLineJoin("round")
	c.SetStrokeStyleString("#0f0")
	c.BeginPath()
	c.Arc(0, 0, 5e-9, 0, 2*math.Pi, false)
	c.Stroke()
	c.SetFont("1px serif") // glyph outlines zoomed so their strokes cross the canvas
	c.StrokeText("O", -1e-9, 1e-9)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
	if p := px(c, 35, 35); p[3] == 0 {
		t.Errorf("arc stroke missing: %v", p)
	}
}
