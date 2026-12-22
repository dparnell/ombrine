package canvas

import (
	"math"
	"testing"
)

// The shadow blur is a Gaussian with σ = shadowBlur/2 (2d.shadow.blur.*).
func TestShadowBlurProfile(t *testing.T) {
	c := newCtx(100, 60)
	c.SetShadowColor("#000")
	c.SetShadowBlur(8)
	c.SetShadowOffsetY(50)
	c.FillRect(-50, -40, 200, 20) // shadow covers y ∈ [10, 30]
	phi := func(x float64) float64 { return 0.5 * (1 + math.Erf(x/math.Sqrt2)) }
	for _, y := range []int{2, 5, 8, 10, 12, 15, 20} {
		yc := float64(y) + 0.5
		sigma := 4.0
		want := 255 * (phi((30-yc)/sigma) - phi((10-yc)/sigma))
		got := float64(px(c, 50, y)[3])
		if math.Abs(got-want) > 12 {
			t.Errorf("y=%d alpha %v, want ≈%.0f", y, got, want)
		}
	}
}
