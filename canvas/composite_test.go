package canvas

import (
	"math"
	"testing"
)

// 2d.composite.operation.*
func TestCompositeOperationAttr(t *testing.T) {
	c := newCtx(10, 10)
	for _, op := range []string{"source-over", "source-in", "source-out", "source-atop", "destination-over", "destination-in",
		"destination-out", "destination-atop", "lighter", "copy", "xor", "multiply", "screen", "overlay", "darken", "lighten",
		"color-dodge", "color-burn", "hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color",
		"luminosity", "clear"} {
		c.SetGlobalCompositeOperation(op)
		if got := c.GlobalCompositeOperation(); got != op {
			t.Errorf("set %q got %q", op, got)
		}
	}
	c.SetGlobalCompositeOperation("xor")
	for _, bad := range []string{"highlight", "darker", "over", "SOURCE-OVER", "source-over\x00", "xor-like", "", "plus-lighter"} {
		c.SetGlobalCompositeOperation(bad)
		if got := c.GlobalCompositeOperation(); got != "xor" {
			t.Errorf("invalid %q accepted: %q", bad, got)
		}
	}
}

// 2d.composite.solid.* (opaque green destination, opaque blue source).
func TestCompositeSolid(t *testing.T) {
	want := map[string][4]int{
		"source-over":      {0, 0, 255, 255},
		"destination-over": {0, 255, 255, 255},
		"source-in":        {0, 0, 255, 255},
		"destination-in":   {0, 255, 255, 255},
		"source-out":       {0, 0, 0, 0},
		"destination-out":  {0, 0, 0, 0},
		"source-atop":      {0, 0, 255, 255},
		"destination-atop": {0, 255, 255, 255},
		"xor":              {0, 0, 0, 0},
		"copy":             {0, 0, 255, 255},
		"lighter":          {0, 255, 255, 255},
	}
	for op, w := range want {
		c := newCtx(100, 50)
		c.SetFillStyleString("rgba(0, 255, 255, 1.0)")
		c.FillRect(0, 0, 100, 50)
		c.SetGlobalCompositeOperation(op)
		c.SetFillStyleString("rgba(0, 0, 255, 1.0)")
		c.FillRect(0, 0, 100, 50)
		assertPixel(t, c, 50, 25, w[0], w[1], w[2], w[3], 5)
	}
}

// 2d.composite.transparent.*: dst rgba(0,255,0,0.5), src rgba(0,0,255,0.75)
func TestCompositeTransparent(t *testing.T) {
	want := map[string][4]int{
		"source-over":      {0, 36, 219, 223},
		"destination-over": {0, 146, 109, 223},
		"source-in":        {0, 0, 255, 96},
		"destination-in":   {0, 255, 0, 96},
		"source-out":       {0, 0, 255, 96},
		"destination-out":  {0, 255, 0, 32},
		"source-atop":      {0, 64, 191, 128},
		"destination-atop": {0, 128, 128, 191},
		"xor":              {0, 64, 191, 128},
		"copy":             {0, 0, 255, 191},
		"lighter":          {0, 128, 191, 255}, // straight color after clamped add: (0,127.5,191) / 1
	}
	for op, w := range want {
		c := newCtx(100, 50)
		c.SetFillStyleString("rgba(0, 255, 0, 0.5)")
		c.FillRect(0, 0, 100, 50)
		c.SetGlobalCompositeOperation(op)
		c.SetFillStyleString("rgba(0, 0, 255, 0.75)")
		c.FillRect(0, 0, 100, 50)
		p := px(c, 50, 25)
		ok := true
		for i := range p {
			if math.Abs(float64(p[i]-w[i])) > 5 {
				ok = false
			}
		}
		if !ok {
			t.Errorf("%s: got %v want %v", op, p, w)
		}
	}
}

// 2d.composite.uncovered.fill.*: unbounded operators clear outside the shape.
func TestCompositeUncovered(t *testing.T) {
	for _, op := range []string{"copy", "source-in", "destination-in", "source-out", "destination-atop"} {
		c := newCtx(100, 50)
		c.SetFillStyleString("rgba(0, 255, 255, 0.5)")
		c.FillRect(0, 0, 100, 50)
		c.SetGlobalCompositeOperation(op)
		c.SetFillStyleString("rgba(0, 0, 255, 0.75)")
		c.Translate(0, 25)
		c.FillRect(0, 50, 100, 50) // entirely outside
		assertPixel(t, c, 15, 15, 0, 0, 0, 0, 5)
	}
	// clip limits the clearing: 2d.composite.clip.*
	for _, op := range []string{"copy", "source-in"} {
		c := newCtx(100, 50)
		c.SetFillStyleString("#0f0")
		c.FillRect(0, 0, 100, 50)
		c.SetGlobalCompositeOperation(op)
		c.Rect(-20, -20, 10, 10)
		c.Clip(NonZero)
		c.SetFillStyleString("#f00")
		c.FillRect(0, 0, 50, 50)
		assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})
	}
}

// 2d.composite.globalAlpha.*
func TestGlobalAlpha(t *testing.T) {
	c := newCtx(100, 50)
	c.SetGlobalAlpha(0.5)
	c.SetGlobalAlpha(math.NaN())
	c.SetGlobalAlpha(1.1)
	c.SetGlobalAlpha(-0.1)
	c.SetGlobalAlpha(math.Inf(1))
	if c.GlobalAlpha() != 0.5 {
		t.Error(c.GlobalAlpha())
	}
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.SetGlobalAlpha(0.01) // 1% of red over green: still almost green
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 2, 253, 0, 255, 2)
	// globalAlpha applies to drawImage and patterns
	c = newCtx(100, 50)
	src := newCtx(10, 10)
	src.SetFillStyleString("#f00")
	src.FillRect(0, 0, 10, 10)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.SetGlobalAlpha(0.01)
	c.DrawImageScaled(src.Bitmap(), 0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 2, 253, 0, 255, 2)
}

// Blend modes on opaque colors.
func TestBlendModes(t *testing.T) {
	cases := []struct {
		op   string
		want [4]int
	}{
		{"multiply", [4]int{128, 64, 0, 255}},
		{"screen", [4]int{255, 192, 128, 255}},
		{"darken", [4]int{128, 128, 0, 255}},
		{"lighten", [4]int{255, 128, 128, 255}},
		{"difference", [4]int{127, 0, 128, 255}},
	}
	for _, tc := range cases {
		c := newCtx(10, 10)
		c.SetFillStyleString("rgb(255, 128, 0)")
		c.FillRect(0, 0, 10, 10)
		c.SetGlobalCompositeOperation(tc.op)
		c.SetFillStyleString("rgb(128, 128, 128)")
		c.FillRect(0, 0, 10, 10)
		w := tc.want
		assertPixel(t, c, 5, 5, w[0], w[1], w[2], w[3], 3)
	}
}
