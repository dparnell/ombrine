package canvas

import (
	"image"
	"image/color"
	"math"

	"browser/css"
	"browser/gfx"
	"browser/internal/geom"
)

type gradientKind int

const (
	linearGradient gradientKind = iota
	radialGradient
	conicGradient
)

// maxColorStops caps the stops of one gradient (hostile scripts).
const maxColorStops = 1 << 14

// CanvasGradient is an opaque gradient object (WHATWG CanvasGradient).
type CanvasGradient struct {
	kind                   gradientKind
	x0, y0, r0, x1, y1, r1 float64
	angle                  float64
	stops                  []gfx.GradientStop
}

// AddColorStop adds a color stop. offset outside [0, 1] (or NaN) raises
// IndexSizeError; an unparsable color raises SyntaxError. currentcolor is
// opaque black.
func (g *CanvasGradient) AddColorStop(offset float64, colorStr string) error {
	if !(offset >= 0 && offset <= 1) {
		return newErr(ErrIndexSize, "offset out of range")
	}
	c, ok := parseColor(colorStr, css.Black)
	if !ok {
		return newErr(ErrSyntax, "invalid color")
	}
	if len(g.stops) >= maxColorStops {
		return nil
	}
	g.stops = append(g.stops, gfx.GradientStop{Offset: offset, Color: color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}})
	return nil
}

func (g *CanvasGradient) gfxPaint() gfx.Paint {
	if g == nil || len(g.stops) == 0 {
		return color.NRGBA{} // no stops: transparent black
	}
	base := gfx.Gradient{Stops: append([]gfx.GradientStop(nil), g.stops...), Spread: gfx.SpreadPad, InterpolateUnpremultiplied: true}
	switch g.kind {
	case radialGradient:
		if g.x0 == g.x1 && g.y0 == g.y1 && g.r0 == g.r1 {
			return color.NRGBA{}
		}
		return &gfx.RadialGradient{X0: g.x0, Y0: g.y0, R0: g.r0, X1: g.x1, Y1: g.y1, R1: g.r1, Gradient: base}
	case conicGradient:
		return &gfx.ConicGradient{CX: g.x0, CY: g.y0, Angle: g.angle, Gradient: base}
	}
	if g.x0 == g.x1 && g.y0 == g.y1 {
		return color.NRGBA{}
	}
	return &gfx.LinearGradient{X0: g.x0, Y0: g.y0, X1: g.x1, Y1: g.y1, Gradient: base}
}

func allFinite(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// CreateLinearGradient returns a linear gradient along (x0,y0)→(x1,y1).
// Non-finite arguments raise TypeError (WebIDL double).
func (c *Context2D) CreateLinearGradient(x0, y0, x1, y1 float64) (*CanvasGradient, error) {
	if !allFinite(x0, y0, x1, y1) {
		return nil, newErr(ErrType, "non-finite argument")
	}
	return &CanvasGradient{kind: linearGradient, x0: x0, y0: y0, x1: x1, y1: y1}, nil
}

// CreateRadialGradient returns a two-circle radial gradient. Negative radii
// raise IndexSizeError; non-finite arguments TypeError.
func (c *Context2D) CreateRadialGradient(x0, y0, r0, x1, y1, r1 float64) (*CanvasGradient, error) {
	if !allFinite(x0, y0, r0, x1, y1, r1) {
		return nil, newErr(ErrType, "non-finite argument")
	}
	if r0 < 0 || r1 < 0 {
		return nil, newErr(ErrIndexSize, "negative radius")
	}
	return &CanvasGradient{kind: radialGradient, x0: x0, y0: y0, r0: r0, x1: x1, y1: y1, r1: r1}, nil
}

// CreateConicGradient returns a conic gradient around (x, y) starting at
// startAngle radians (0 = +x axis, clockwise).
func (c *Context2D) CreateConicGradient(startAngle, x, y float64) (*CanvasGradient, error) {
	if !allFinite(startAngle, x, y) {
		return nil, newErr(ErrType, "non-finite argument")
	}
	return &CanvasGradient{kind: conicGradient, x0: x, y0: y, angle: startAngle}, nil
}

// Repetition is a pattern repetition mode.
type Repetition = gfx.RepeatMode

// ParseRepetition maps a createPattern repetition string ("" = "repeat").
func ParseRepetition(s string) (Repetition, bool) {
	switch s {
	case "", "repeat":
		return gfx.Repeat, true
	case "repeat-x":
		return gfx.RepeatX, true
	case "repeat-y":
		return gfx.RepeatY, true
	case "no-repeat":
		return gfx.NoRepeat, true
	}
	return 0, false
}

// CanvasPattern is an opaque pattern object (WHATWG CanvasPattern). It holds
// a snapshot of the source pixels taken at creation.
type CanvasPattern struct {
	img       *image.RGBA
	repeat    gfx.RepeatMode
	transform geom.Matrix
	filter    gfx.Filter // set at draw time from imageSmoothing
}

// SetTransform sets the pattern matrix (DOMMatrix2DInit already converted
// by the bindings). Non-finite components are ignored.
func (p *CanvasPattern) SetTransform(m geom.Matrix) {
	if !allFinite(m.A, m.B, m.C, m.D, m.E, m.F) {
		return
	}
	p.transform = m
}

// Transform returns the pattern matrix.
func (p *CanvasPattern) Transform() geom.Matrix { return p.transform }

func (p *CanvasPattern) gfxPaint() gfx.Paint {
	if p == nil || p.img == nil {
		return color.NRGBA{}
	}
	return &gfx.Pattern{Image: p.img, Repeat: p.repeat, Transform: p.transform, Filter: p.filter}
}

// CreatePattern creates a pattern from src (any decoded image or another
// canvas' bitmap). repetition is "", "repeat", "repeat-x", "repeat-y" or
// "no-repeat" (else SyntaxError). An empty source raises InvalidStateError.
func (c *Context2D) CreatePattern(src image.Image, repetition string) (*CanvasPattern, error) {
	if src == nil {
		return nil, newErr(ErrType, "no image")
	}
	b := src.Bounds()
	if b.Empty() {
		return nil, newErr(ErrInvalidState, "image has no pixels")
	}
	rep, ok := ParseRepetition(repetition)
	if !ok {
		return nil, newErr(ErrSyntax, "invalid repetition")
	}
	if int64(b.Dx())*int64(b.Dy()) > MaxPixels {
		return nil, newErr(ErrInvalidState, "image too large")
	}
	snap := snapshotRGBA(src)
	return &CanvasPattern{img: snap, repeat: rep, transform: geom.Identity}, nil
}

// snapshotRGBA returns a private premultiplied copy of src translated so its
// bounds start at (0, 0).
func snapshotRGBA(src image.Image) *image.RGBA {
	r := gfx.ToRGBA(src)
	b := r.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		so := r.PixOffset(b.Min.X, b.Min.Y+y)
		copy(out.Pix[y*out.Stride:y*out.Stride+4*b.Dx()], r.Pix[so:so+4*b.Dx()])
	}
	return out
}
