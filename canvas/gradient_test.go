package canvas

import (
	"math"
	"testing"
)

// 2d.gradient.*
func TestGradientErrors(t *testing.T) {
	c := newCtx(100, 50)
	g, _ := c.CreateLinearGradient(0, 0, 100, 0)
	assertErrName(t, g.AddColorStop(-1, "#000"), "IndexSizeError")
	assertErrName(t, g.AddColorStop(2, "#000"), "IndexSizeError")
	assertErrName(t, g.AddColorStop(math.NaN(), "#000"), "IndexSizeError")
	assertErrName(t, g.AddColorStop(0, ""), "SyntaxError")
	assertErrName(t, g.AddColorStop(0, "rgb(NaN%, NaN%, NaN%)"), "SyntaxError")
	assertErrName(t, g.AddColorStop(0, "null"), "SyntaxError")
	_, err := c.CreateLinearGradient(math.Inf(1), 0, 1, 0)
	assertErrName(t, err, "TypeError")
	_, err = c.CreateRadialGradient(0, 0, -0.1, 0, 0, 1)
	assertErrName(t, err, "IndexSizeError")
	_, err = c.CreateRadialGradient(0, 0, 1, 0, 0, -0.1)
	assertErrName(t, err, "IndexSizeError")
	_, err = c.CreateRadialGradient(0, 0, 1, 0, math.NaN(), 1)
	assertErrName(t, err, "TypeError")
	_, err = c.CreateConicGradient(math.NaN(), 0, 0)
	assertErrName(t, err, "TypeError")
}

func TestLinearGradient(t *testing.T) {
	// 2d.gradient.interpolate.solid
	c := newCtx(100, 50)
	g, _ := c.CreateLinearGradient(0, 0, 100, 0)
	g.AddColorStop(0, "#0f0")
	g.AddColorStop(1, "#0f0")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})

	// interpolate.colour
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	g.AddColorStop(0, "#ff0")
	g.AddColorStop(1, "#00f")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 25, 25, 191, 191, 63, 255, 3)
	assertPixel(t, c, 50, 25, 127, 127, 127, 255, 3)
	assertPixel(t, c, 75, 25, 63, 63, 191, 255, 3)

	// interpolate.colouralpha: non-premultiplied interpolation
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	g.AddColorStop(0, "rgba(255,255,0, 0)")
	g.AddColorStop(1, "rgba(0,0,255, 1)")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 25, 25, 190, 190, 65, 65, 3)
	assertPixel(t, c, 50, 25, 126, 126, 128, 128, 3)

	// interpolate.overlap: equal offsets → hard edge, later stop wins after
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	g.AddColorStop(0, "#f00")
	g.AddColorStop(0.5, "#f00")
	g.AddColorStop(0.5, "#0f0")
	g.AddColorStop(1, "#0f0")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 48, 25, 255, 0, 0, 255, 3)
	assertGreen(t, c, [2]int{52, 25})

	// empty gradient: transparent
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// zerosize: x0==x1, y0==y1 paints nothing
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(50, 25, 50, 25)
	g.AddColorStop(0, "#f00")
	g.AddColorStop(1, "#f00")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// gradient follows the CTM at fill time (2d.gradient.linear.transform.1)
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 200, 0)
	g.AddColorStop(0, "#f00")
	g.AddColorStop(0.25, "#0f0")
	g.AddColorStop(0.75, "#0f0")
	g.AddColorStop(1, "#f00")
	c.SetFillStyleGradient(g)
	c.Translate(-50, 0)
	c.FillRect(50, 0, 100, 50)
	assertGreen(t, c, [2]int{25, 25}, [2]int{50, 25}, [2]int{75, 25})

	// stops added after setting fillStyle are honored
	c = newCtx(100, 50)
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	c.SetFillStyleGradient(g)
	g.AddColorStop(0, "#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})

	// currentColor in addColorStop is black
	c = newCtx(100, 50)
	c.SetElementStyle(ElementStyle{Color: rgb(255, 0, 0)})
	g, _ = c.CreateLinearGradient(0, 0, 100, 0)
	g.AddColorStop(0, "currentColor")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 255, 0)
}

func TestRadialGradient(t *testing.T) {
	// 2d.gradient.radial.inside1
	c := newCtx(100, 50)
	red(c)
	g, _ := c.CreateRadialGradient(50, 25, 100, 50, 25, 200)
	g.AddColorStop(0, "#0f0")
	g.AddColorStop(1, "#f00")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{50, 25}, [2]int{98, 48})

	// equal circles: nothing painted
	c = newCtx(100, 50)
	g, _ = c.CreateRadialGradient(50, 25, 10, 50, 25, 10)
	g.AddColorStop(0, "#f00")
	g.AddColorStop(1, "#f00")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)

	// 2d.gradient.radial.outside1: cone outside both circles
	c = newCtx(100, 50)
	red(c)
	g, _ = c.CreateRadialGradient(200, 25, 10, 200, 25, 20)
	g.AddColorStop(0, "#f00")
	g.AddColorStop(1, "#0f0")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{1, 1}, [2]int{50, 25}, [2]int{98, 48})
}

func TestConicGradient(t *testing.T) {
	c := newCtx(100, 100)
	g, _ := c.CreateConicGradient(0, 50, 50)
	g.AddColorStop(0, "#0f0")
	g.AddColorStop(0.5, "#0f0")
	g.AddColorStop(0.5, "#00f")
	g.AddColorStop(1, "#00f")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 100)
	// angle 0 = +x, clockwise (y down): first half covers the bottom half
	assertGreen(t, c, [2]int{50, 90})
	assertPixel(t, c, 50, 10, 0, 0, 255, 255, 3)
	// start angle rotates
	c = newCtx(100, 100)
	g, _ = c.CreateConicGradient(math.Pi, 50, 50)
	g.AddColorStop(0, "#0f0")
	g.AddColorStop(0.5, "#0f0")
	g.AddColorStop(0.5, "#00f")
	g.AddColorStop(1, "#00f")
	c.SetFillStyleGradient(g)
	c.FillRect(0, 0, 100, 100)
	assertGreen(t, c, [2]int{50, 10})
}
