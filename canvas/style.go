package canvas

import (
	"fmt"
	"image/color"

	"browser/css"
	"browser/gfx"
)

// paintStyle is a fillStyle/strokeStyle value: a color, a gradient or a
// pattern (exactly one is meaningful; gradient/pattern take precedence).
type paintStyle struct {
	color css.Color // straight alpha
	grad  *CanvasGradient
	pat   *CanvasPattern
}

// value returns the IDL value: a serialized color string, *CanvasGradient or
// *CanvasPattern.
func (p paintStyle) value() any {
	switch {
	case p.grad != nil:
		return p.grad
	case p.pat != nil:
		return p.pat
	}
	return SerializeColor(p.color)
}

// paint converts the style to a gfx paint (resolved at draw time so later
// addColorStop calls are honored).
func (p paintStyle) paint() gfx.Paint {
	switch {
	case p.grad != nil:
		return p.grad.gfxPaint()
	case p.pat != nil:
		return p.pat.gfxPaint()
	}
	return gfx.Solid{R: p.color.R, G: p.color.G, B: p.color.B, A: p.color.A}
}

// SerializeColor serializes a color the way canvas getters do: "#rrggbb" for
// opaque colors, "rgba(r, g, b, a)" otherwise.
func SerializeColor(c css.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	c.Current = false
	return c.String()
}

// parseColor parses a CSS color for the canvas. currentcolor resolves to
// cur (black when the context has no element color).
func parseColor(s string, cur css.Color) (css.Color, bool) {
	if len(s) > maxCSSInput {
		return css.Color{}, false
	}
	c, ok := css.ParseColor(s)
	if !ok {
		return css.Color{}, false
	}
	if c.Current {
		return cur, true
	}
	return c, true
}

// ParseColor parses a CSS color string as the canvas does (currentcolor is
// black). It returns the straight-alpha color.
func ParseColor(s string) (color.NRGBA, bool) {
	c, ok := parseColor(s, css.Black)
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}, ok
}
