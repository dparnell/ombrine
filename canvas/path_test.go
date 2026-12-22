package canvas

import (
	"math"
	"testing"

	"browser/internal/geom"
)

func red(c *Context2D) {
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
}

func TestFillRectBasic(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25}, [2]int{0, 0}, [2]int{99, 49})
}

// 2d.fillRect.negative, 2d.fillRect.zero, 2d.fillRect.nonfinite
func TestFillRectEdgeCases(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 50, 25)
	c.FillRect(100, 0, -50, 25)
	c.FillRect(0, 50, 50, -25)
	c.FillRect(100, 50, -50, -25)
	assertGreen(t, c, [2]int{25, 12}, [2]int{75, 12}, [2]int{25, 37}, [2]int{75, 37})

	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 0)
	c.FillRect(0, 0, 0, 50)
	c.FillRect(0, 0, 0, 0)
	inf := math.Inf(1)
	c.FillRect(inf, 0, 100, 50)
	c.FillRect(0, math.NaN(), 100, 50)
	c.FillRect(0, 0, inf, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)
}

// 2d.clearRect.*
func TestClearRect(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	c.SetGlobalAlpha(0.1)
	c.SetGlobalCompositeOperation("destination-atop")
	c.SetShadowColor("#f00")
	c.SetShadowBlur(4)
	c.ClearRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.BeginPath()
	c.Rect(0, 0, 100, 50)
	c.ClearRect(0, 0, 16, 16)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{8, 8}) // clearRect does not touch the path

	// clip applies
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.BeginPath()
	c.Rect(0, 0, 16, 16)
	c.Clip(NonZero)
	c.ClearRect(0, 0, 100, 50)
	assertPixel(t, c, 8, 8, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{50, 25})
}

func TestStrokeRect(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.StrokeRect(25, 24, 50, 2)
	assertGreen(t, c, [2]int{0, 0}, [2]int{99, 49}, [2]int{50, 25})

	// 2d.strokeRect.zero.4: zero height strokes a line
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.StrokeRect(0, 25, 100, 0)
	assertGreen(t, c, [2]int{50, 1}, [2]int{50, 48})

	// both zero: nothing
	c = newCtx(100, 50)
	c.SetStrokeStyleString("#f00")
	c.SetLineWidth(250)
	c.SetLineCap("round")
	c.StrokeRect(50, 25, 0, 0)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)
}

// 2d.path.initial / beginPath / closePath
func TestPathBasics(t *testing.T) {
	c := newCtx(100, 50)
	c.ClosePath()
	c.SetFillStyleString("#f00")
	c.Fill(NonZero)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	c.Rect(0, 0, 100, 50)
	c.BeginPath()
	c.Fill(NonZero)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// closePath then lineTo starts at the subpath start
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.MoveTo(-100, 25)
	c.LineTo(-100, -1000)
	c.ClosePath()
	c.LineTo(1000, 25)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})
}

// 2d.path.moveTo.nonfinite etc: non-finite args are ignored.
func TestPathNonFinite(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	inf, nan := math.Inf(1), math.NaN()
	c.MoveTo(0, 0)
	c.LineTo(100, 0)
	c.MoveTo(inf, 50)
	c.LineTo(nan, 50)
	c.QuadraticCurveTo(inf, 0, 50, 50)
	c.BezierCurveTo(0, 0, 0, nan, 50, 50)
	c.LineTo(100, 50)
	c.LineTo(0, 50)
	c.SetFillStyleString("#0f0")
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25}, [2]int{90, 45})
	if err := c.Arc(0, 0, -1, nan, 0, false); err != nil {
		t.Errorf("non-finite args must win over negative radius: %v", err)
	}
	if err := c.RoundRect(0, 0, 10, 10, R(nan)); err != nil {
		t.Error(err)
	}
}

// 2d.path.transformation.*
func TestPathTransformation(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.Translate(-100, 0)
	c.Rect(100, 0, 100, 50)
	c.Translate(0, -100)
	c.SetFillStyleString("#0f0")
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25})

	// 2d.path.transformation.changing
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.MoveTo(0, 0)
	c.Translate(100, 0)
	c.LineTo(0, 0)
	c.Translate(0, 50)
	c.LineTo(0, 0)
	c.Translate(-100, 0)
	c.LineTo(0, 0)
	c.Translate(1000, 1000)
	c.Rotate(math.Pi / 2)
	c.Scale(0.1, 0.1)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25}, [2]int{1, 1}, [2]int{98, 48})

	// 2d.path.transformation.multiple
	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.Rect(0, 0, 100, 50)
	c.Fill(NonZero)
	c.SetFillStyleString("#0f0")
	c.Translate(-100, 0)
	c.Fill(NonZero) // path is in device space: still covers the canvas
	assertGreen(t, c, [2]int{50, 25})
}

// 2d.path.stroke.scale1 / scale2 / skew: line width follows the CTM at stroke time.
func TestStrokeTransform(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.BeginPath()
	c.Rect(25, 12.5, 50, 25)
	c.Save()
	c.Scale(50, 25)
	c.SetStrokeStyleString("#0f0")
	c.Stroke()
	c.Restore()
	c.BeginPath()
	c.Rect(-25, -12.5, 150, 75)
	c.Save()
	c.Scale(50, 25)
	c.SetStrokeStyleString("#f00")
	c.Stroke()
	c.Restore()
	assertGreen(t, c, [2]int{0, 0}, [2]int{50, 0}, [2]int{99, 0}, [2]int{0, 25}, [2]int{50, 25}, [2]int{99, 25}, [2]int{0, 49}, [2]int{99, 49})

	// stroke with non-invertible CTM draws nothing
	c = newCtx(100, 50)
	c.Rect(0, 0, 100, 50)
	c.Scale(0, 1)
	c.SetStrokeStyleString("#f00")
	c.SetLineWidth(200)
	c.Stroke()
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)
}

// 2d.path.arc.*
func TestArc(t *testing.T) {
	// 2d.path.arc.angle.3: wraps around (start > end, ccw=false)
	c := newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.MoveTo(100, 0)
	c.Arc(100, 0, 150, (512+1.5)*math.Pi, (1024-1)*math.Pi, false)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25})

	// 2d.path.arc.twopie.1: almost-full ccw arc → tiny arc, nothing visible
	c = newCtx(100, 50)
	c.SetStrokeStyleString("#f00")
	c.SetLineWidth(100)
	c.BeginPath()
	c.Arc(50, 25, 50, 0, 2*math.Pi-1e-4, true)
	c.Stroke()
	assertPixel(t, c, 50, 20, 0, 0, 0, 0, 0)

	// 2d.path.arc.twopie.3: just over 2π cw → full circle
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(100)
	c.BeginPath()
	c.Arc(50, 25, 50, 0, 2*math.Pi+1e-4, false)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 20})

	// 2d.path.arc.zero.1: zero sweep draws nothing
	c = newCtx(100, 50)
	c.SetStrokeStyleString("#f00")
	c.SetLineWidth(100)
	c.BeginPath()
	c.Arc(50, 25, 50, 0, 0, true)
	c.Stroke()
	assertPixel(t, c, 50, 20, 0, 0, 0, 0, 0)

	// 2d.path.arc.negative
	err := c.Arc(0, 0, -1, 0, 0, true)
	assertErrName(t, err, "IndexSizeError")

	// 2d.path.arc.zeroradius: line from start point
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.Arc(200, 25, 0, 0, math.Pi, true)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// 2d.path.arc.end: current point is the arc end
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(-100, 0)
	c.Arc(-50, 25, 50, 1.5*math.Pi, 2*math.Pi, false)
	c.LineTo(100, 25)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// 2d.path.arc.scale.1: arcs follow non-uniform transforms
	c = newCtx(100, 50)
	red(c)
	c.Scale(2, 0.5)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.Arc(25, 50, 56, 0, 2*math.Pi, false)
	c.Fill(NonZero)
	c.SetFillStyleString("#f00")
	c.BeginPath()
	c.MoveTo(-25, 50)
	c.Arc(-25, 50, 24, 0, 2*math.Pi, false)
	c.MoveTo(75, 50)
	c.Arc(75, 50, 24, 0, 2*math.Pi, false)
	c.MoveTo(25, -25)
	c.Arc(25, -25, 24, 0, 2*math.Pi, false)
	c.MoveTo(25, 125)
	c.Arc(25, 125, 24, 0, 2*math.Pi, false)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{0, 0}, [2]int{50, 0}, [2]int{99, 0}, [2]int{0, 25}, [2]int{50, 25}, [2]int{99, 25}, [2]int{0, 49}, [2]int{50, 49}, [2]int{99, 49})
}

// 2d.path.arcTo.*
func TestArcTo(t *testing.T) {
	// coincide.1: (x0,y0) == (x1,y1) → line to (x1, y1)
	c := newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.LineTo(100, 25)
	c.ArcTo(100, 25, 100, 100, 1)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 1}, [2]int{50, 25}, [2]int{50, 48})

	// coincide.2: (x1,y1) == (x2,y2) → line to (x1,y1)
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.ArcTo(100, 25, 100, 25, 1)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// collinear.1: points on a line → line to (x1, y1)
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.ArcTo(100, 25, 200, 25, 1)
	c.Stroke()
	c.SetStrokeStyleString("#f00")
	c.BeginPath()
	c.MoveTo(-100, 25)
	c.ArcTo(0, 25, 100, 25, 1)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// collinear.3: backwards collinear → line to (x1,y1) only
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.ArcTo(100, 25, 10, 25, 1)
	c.Stroke()
	c.SetStrokeStyleString("#f00")
	c.BeginPath()
	c.MoveTo(100, 25)
	c.ArcTo(200, 25, 110, 25, 1)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// zero radius: line to (x1, y1), current point (x1, y1)
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, -25)
	c.ArcTo(100, -25, 100, 25, 0)
	c.LineTo(100, 25)
	c.Stroke()
	c.BeginPath()
	c.MoveTo(0, 25)
	c.ArcTo(100, 25, 100, 75, 0)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// emptysubpath: arcTo with no subpath moves to (x1, y1)
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.ArcTo(0, 25, 50, 250, 10)
	c.LineTo(100, 25)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})

	// negative radius
	assertErrName(t, c.ArcTo(0, 0, 0, 0, -1), "IndexSizeError")

	// arcTo.shape.curve1-ish: tangent arc sits in the corner
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.MoveTo(0, 0)
	c.ArcTo(100, 0, 100, 50, 50)
	c.LineTo(100, 50)
	c.LineTo(0, 50)
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{40, 25}, [2]int{60, 10})
	assertPixel(t, c, 97, 3, 0, 0, 0, 0, 2) // outside the rounded corner

	// arcTo under a scale transform uses the user-space current point
	c = newCtx(100, 50)
	red(c)
	c.Scale(0.5, 0.5)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(100)
	c.BeginPath()
	c.MoveTo(0, 50)
	c.ArcTo(200, 50, 200, 100, 0)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})
}

// 2d.path.ellipse with rotation.
func TestEllipseRotation(t *testing.T) {
	c := newCtx(100, 100)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	if err := c.Ellipse(50, 50, 40, 10, math.Pi/2, 0, 2*math.Pi, false); err != nil {
		t.Fatal(err)
	}
	c.Fill(NonZero)
	// rotated 90°: tall ellipse
	assertGreen(t, c, [2]int{50, 15}, [2]int{50, 85})
	assertPixel(t, c, 15, 50, 0, 0, 0, 0, 0)
	assertErrName(t, c.Ellipse(0, 0, -1, 1, 0, 0, 1, false), "IndexSizeError")
	assertErrName(t, c.Ellipse(0, 0, 1, -1, 0, 0, 1, false), "IndexSizeError")
}

// 2d.path.roundrect.*
func TestRoundRect(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, R(20))
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25}, [2]int{50, 1}, [2]int{1, 25})
	assertPixel(t, c, 1, 1, 0, 0, 0, 0, 0)
	assertPixel(t, c, 98, 48, 0, 0, 0, 0, 0)

	// 2 radii: [ul/lr, ur/ll]
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, R(20), R(0))
	c.Fill(NonZero)
	assertPixel(t, c, 1, 1, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{98, 1}, [2]int{1, 48})
	assertPixel(t, c, 98, 48, 0, 0, 0, 0, 0)

	// 3 radii: [ul, ur/ll, lr]
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, R(0), R(20), R(0))
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{1, 1}, [2]int{98, 48})
	assertPixel(t, c, 98, 1, 0, 0, 0, 0, 0)
	assertPixel(t, c, 1, 48, 0, 0, 0, 0, 0)

	// elliptical DOMPointInit radii
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, Radius{40, 5})
	c.Fill(NonZero)
	assertPixel(t, c, 4, 1, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{1, 10})

	// radii are scaled down to fit
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, R(1000))
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25}, [2]int{50, 1}, [2]int{25, 25})

	// errors
	assertErrName(t, c.RoundRect(0, 0, 10, 10, R(-1)), "RangeError")
	assertErrName(t, c.RoundRect(0, 0, 10, 10, Radius{1, -1}), "RangeError")
	assertErrName(t, c.RoundRect(0, 0, 10, 10, R(1), R(1), R(1), R(1), R(1)), "RangeError")
	if err := c.RoundRect(0, 0, 10, 10, R(math.Inf(1)), R(-1)); err != nil {
		t.Errorf("non-finite radius should return silently: %v", err)
	}
	if err := c.RoundRect(0, 0, 10, 10); err != nil {
		t.Error(err)
	}

	// negative width: flips, and leaves a new subpath at (x, y)
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(100, 50, -100, -50, R(0))
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25}, [2]int{1, 1})

	// winding: a mirrored roundRect inside a normal one cancels with nonzero
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.BeginPath()
	c.RoundRect(0, 0, 100, 50, R(5))
	c.RoundRect(75, 10, -50, 30, R(5)) // reversed winding
	c.Fill(NonZero)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{10, 25})
}

// 2d.path.rect.*
func TestRectSubpath(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(50)
	c.BeginPath()
	c.Rect(200, 100, 400, 1000)
	c.LineTo(-2000, -1000)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})
}

// 2d.path.isPointInPath.*
func TestIsPointInPath(t *testing.T) {
	c := newCtx(100, 50)
	c.Rect(0, 0, 20, 20)
	if !c.IsPointInPath(10, 10, NonZero) || c.IsPointInPath(30, 10, NonZero) {
		t.Error("basic")
	}
	// edges are inside
	if !c.IsPointInPath(0, 0, NonZero) || !c.IsPointInPath(20, 20, NonZero) || !c.IsPointInPath(10, 0, NonZero) {
		t.Error("edge")
	}
	if c.IsPointInPath(math.NaN(), 0, NonZero) || c.IsPointInPath(math.Inf(1), 0, NonZero) {
		t.Error("nonfinite")
	}
	// transform.1: path built after translate
	c = newCtx(100, 50)
	c.Translate(50, 0)
	c.Rect(0, 0, 20, 20)
	for _, tc := range []struct {
		x    float64
		want bool
	}{{-40, false}, {10, false}, {49, false}, {51, true}, {69, true}, {71, false}} {
		if got := c.IsPointInPath(tc.x, 10, NonZero); got != tc.want {
			t.Errorf("transform.1 x=%v got %v", tc.x, got)
		}
	}
	// transform.2: path before translate
	c = newCtx(100, 50)
	c.Rect(50, 0, 20, 20)
	c.Translate(50, 0)
	if !c.IsPointInPath(51, 10, NonZero) || c.IsPointInPath(101, 10, NonZero) {
		t.Error("transform.2")
	}
	// Path2D is transformed by the current CTM
	c = newCtx(100, 50)
	p := NewPath2D()
	p.Rect(0, 0, 20, 20)
	c.Translate(50, 0)
	if !c.IsPointInPath2D(p, 51, 10, NonZero) || c.IsPointInPath2D(p, 10, 10, NonZero) {
		t.Error("path2d transform")
	}
	// winding
	c = newCtx(100, 50)
	c.Rect(0, 0, 100, 100)
	c.Rect(25, 25, 50, 50)
	if !c.IsPointInPath(50, 50, NonZero) || c.IsPointInPath(50, 50, EvenOdd) {
		t.Error("winding")
	}
	// arc
	c = newCtx(100, 50)
	c.Arc(50, 25, 10, 0, math.Pi, false)
	if !c.IsPointInPath(50, 30, NonZero) || c.IsPointInPath(50, 20, NonZero) {
		t.Error("arc")
	}
}

func TestIsPointInStroke(t *testing.T) {
	c := newCtx(100, 50)
	c.SetLineWidth(10)
	c.MoveTo(10, 25)
	c.LineTo(90, 25)
	if !c.IsPointInStroke(50, 25) || !c.IsPointInStroke(50, 29) || c.IsPointInStroke(50, 31) {
		t.Error("basic")
	}
	// line width transformed by CTM at test time
	c.Scale(2, 2)
	if !c.IsPointInStroke(50, 33) {
		t.Error("scaled width")
	}
	// cap
	c = newCtx(100, 50)
	c.SetLineWidth(10)
	c.MoveTo(10, 25)
	c.LineTo(90, 25)
	if c.IsPointInStroke(7, 25) {
		t.Error("butt cap")
	}
	c.SetLineCap("square")
	if !c.IsPointInStroke(7, 25) {
		t.Error("square cap")
	}
	// dashes
	c.SetLineCap("butt")
	c.SetLineDash([]float64{10, 10})
	if !c.IsPointInStroke(15, 25) || c.IsPointInStroke(25, 25) {
		t.Error("dash")
	}
	p := NewPath2D()
	p.Rect(10, 10, 30, 30)
	c.SetLineDash(nil)
	if !c.IsPointInStroke2D(p, 10, 25) || c.IsPointInStroke2D(p, 25, 25) {
		t.Error("path2d")
	}
}

func TestTransforms(t *testing.T) {
	c := newCtx(100, 50)
	c.Translate(10, 20)
	c.Scale(2, 3)
	if m := c.GetTransform(); m != (geom.Matrix{A: 2, D: 3, E: 10, F: 20}) {
		t.Errorf("got %+v", m)
	}
	c.Rotate(math.NaN())
	c.Scale(math.Inf(1), 1)
	c.Translate(0, math.NaN())
	c.Transform(1, 0, 0, 1, math.NaN(), 0)
	c.SetTransform(1, 0, 0, 1, 0, math.Inf(-1))
	if m := c.GetTransform(); m != (geom.Matrix{A: 2, D: 3, E: 10, F: 20}) {
		t.Errorf("non-finite changed matrix: %+v", m)
	}
	c.SetTransform(1, 2, 3, 4, 5, 6)
	if m := c.GetTransform(); m != (geom.Matrix{A: 1, B: 2, C: 3, D: 4, E: 5, F: 6}) {
		t.Errorf("setTransform: %+v", m)
	}
	c.ResetTransform()
	if c.GetTransform() != geom.Identity {
		t.Error("reset")
	}
	// 2d.transformation.transform.multiply
	c.Transform(1, 2, 3, 4, 5, 6)
	c.Transform(-2, 1, 3/2.0, -1/2.0, 1, 2)
	if m := c.GetTransform(); m != (geom.Matrix{A: 1, B: 0, C: 0, D: 1, E: 12, F: 16}) {
		t.Errorf("multiply: %+v", m)
	}
	// rotate direction
	c = newCtx(100, 50)
	red(c)
	c.Rotate(math.Pi / 2)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, -100, 50, 100)
	assertGreen(t, c, [2]int{50, 25})
}

func TestPath2D(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	p := NewPath2D()
	p.Rect(0, 0, 100, 50)
	c.SetFillStyleString("#0f0")
	c.FillPath(p, NonZero)
	assertGreen(t, c, [2]int{50, 25})

	// Path2D is transformed at use time
	c = newCtx(100, 50)
	red(c)
	p = NewPath2D()
	p.Rect(0, 0, 50, 25)
	c.Scale(2, 2)
	c.SetFillStyleString("#0f0")
	c.FillPath(p, NonZero)
	assertGreen(t, c, [2]int{99, 49}, [2]int{1, 1})

	// addPath with a matrix
	c = newCtx(100, 50)
	red(c)
	a := NewPath2D()
	a.Rect(0, 0, 50, 50)
	b := NewPath2D()
	b.AddPath(a, geom.Identity)
	b.AddPath(a, geom.Translate(50, 0))
	b.AddPath(a, geom.Matrix{A: math.NaN(), D: 1}) // ignored
	c.SetFillStyleString("#0f0")
	c.FillPath(b, NonZero)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})

	// addPath of itself
	a.AddPath(a, geom.Translate(50, 0))
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.FillPath(a, NonZero)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})

	// stroke and clip with Path2D
	c = newCtx(100, 50)
	red(c)
	cl := NewPath2D()
	cl.Rect(0, 0, 50, 50)
	c.ClipPath(cl, NonZero)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{25, 25})
	assertPixel(t, c, 75, 25, 255, 0, 0, 255, 0)

	// clone is independent
	q := ClonePath2D(p)
	q.Rect(0, 0, 1, 1)
	if len(p.GfxPath().Points()) == len(q.GfxPath().Points()) {
		t.Error("clone shares storage")
	}
}

func TestParsePath2D(t *testing.T) {
	c := newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.FillPath(ParsePath2D("M0,0 L100,0 100,50 L0 50Z"), NonZero)
	assertGreen(t, c, [2]int{50, 25})

	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.FillPath(ParsePath2D("m0 0h100v50h-100z"), NonZero)
	assertGreen(t, c, [2]int{50, 25})

	// error: stops at the error but keeps what was parsed
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.FillPath(ParsePath2D("M0 0 H100 V50 H0 Z M 10 10 L x"), NonZero)
	assertGreen(t, c, [2]int{50, 25})

	// arcs and curves parse
	p := ParsePath2D("M10 25 A 15 15 0 1 1 40 25 Q 50 0 60 25 T 80 25 C 85 0 90 0 95 25 S 99 40 99 25 z")
	if len(p.GfxPath().Points()) < 10 {
		t.Errorf("curves not parsed: %d points", len(p.GfxPath().Points()))
	}
	// compact arc flags
	p = ParsePath2D("M0 0a10 10 0 1110 10")
	if len(p.GfxPath().Points()) < 3 {
		t.Error("compact arc flags")
	}
	// must start with moveto
	if !ParsePath2D("L 10 10").GfxPath().Empty() {
		t.Error("path without moveto")
	}
}
