package canvas

import (
	"errors"
	"image/color"
	"math"
	"sync"
	"testing"

	"browser/css"
	"browser/gfx/text"
	"browser/internal/geom"
)

var (
	testFontsOnce sync.Once
	testFonts     *text.FontDB
)

// fonts returns a deterministic font database (embedded Go fonts only).
func fonts() *text.FontDB {
	testFontsOnce.Do(func() {
		testFonts = text.NewFontDB()
		testFonts.SetSystemFontDirs(nil)
	})
	return testFonts
}

func newCtx(w, h int) *Context2D {
	return NewContext2D(w, h, fonts(), DefaultOptions())
}

// px returns the non-premultiplied pixel at (x, y), like getImageData.
func px(c *Context2D, x, y int) [4]int {
	id, err := c.GetImageData(x, y, 1, 1)
	if err != nil {
		panic(err)
	}
	return [4]int{int(id.Data[0]), int(id.Data[1]), int(id.Data[2]), int(id.Data[3])}
}

// assertPixel is WPT's _assertPixelApprox.
func assertPixel(t *testing.T, c *Context2D, x, y int, r, g, b, a int, tol int) {
	t.Helper()
	p := px(c, x, y)
	want := [4]int{r, g, b, a}
	for i := range p {
		if d := p[i] - want[i]; d > tol || d < -tol {
			t.Errorf("pixel (%d,%d) = %v, want %v ±%d", x, y, p, want, tol)
			return
		}
	}
}

func assertGreen(t *testing.T, c *Context2D, pts ...[2]int) {
	t.Helper()
	for _, p := range pts {
		assertPixel(t, c, p[0], p[1], 0, 255, 0, 255, 2)
	}
}

func assertErrName(t *testing.T, err error, name string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Name != name {
		t.Fatalf("error = %v, want %s", err, name)
	}
}

func near2(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func rgb(r, g, b uint8) css.Color { return css.RGB(r, g, b) }

func geomTranslate(x, y float64) geom.Matrix { return geom.Translate(x, y) }

func rgbaN(r, g, b, a uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: a} }
