package svg

import (
	"math"

	"browser/internal/geom"
)

// maxTransforms bounds the number of functions in a transform list.
const maxTransforms = 10000

// parseTransform parses the SVG transform attribute grammar (SVG 1.1 §7.6 /
// CSS Transforms 1 §7). ok is false on any syntax error; callers then
// ignore the attribute (identity), as browsers do.
func parseTransform(s string) (geom.Matrix, bool) {
	p := scanner{s: s}
	m := geom.Identity
	p.skipWsp()
	n := 0
	for !p.eof() {
		n++
		if n > maxTransforms {
			return geom.Identity, false
		}
		start := p.i
		for !p.eof() && ((p.peek() >= 'a' && p.peek() <= 'z') || (p.peek() >= 'A' && p.peek() <= 'Z')) {
			p.i++
		}
		name := p.s[start:p.i]
		p.skipWsp()
		if p.peek() != '(' {
			return geom.Identity, false
		}
		p.i++
		p.skipWsp()
		var args [6]float64
		na := 0
		for !p.eof() && p.peek() != ')' {
			if na == 6 {
				return geom.Identity, false
			}
			v, ok := p.number()
			if !ok {
				return geom.Identity, false
			}
			args[na] = v
			na++
			if p.skipCommaWsp() && p.peek() == ')' {
				return geom.Identity, false
			}
		}
		if p.peek() != ')' {
			return geom.Identity, false
		}
		p.i++
		var t geom.Matrix
		switch name {
		case "matrix":
			if na != 6 {
				return geom.Identity, false
			}
			t = geom.Matrix{A: args[0], B: args[1], C: args[2], D: args[3], E: args[4], F: args[5]}
		case "translate":
			switch na {
			case 1:
				t = geom.Translate(args[0], 0)
			case 2:
				t = geom.Translate(args[0], args[1])
			default:
				return geom.Identity, false
			}
		case "scale":
			switch na {
			case 1:
				t = geom.Scale(args[0], args[0])
			case 2:
				t = geom.Scale(args[0], args[1])
			default:
				return geom.Identity, false
			}
		case "rotate":
			a := args[0] * math.Pi / 180
			switch na {
			case 1:
				t = rotateDeg(args[0])
			case 3:
				cx, cy := args[1], args[2]
				t = geom.Translate(cx, cy).Mul(rotateDeg(args[0])).Mul(geom.Translate(-cx, -cy))
			default:
				return geom.Identity, false
			}
			_ = a
		case "skewX":
			if na != 1 {
				return geom.Identity, false
			}
			t = geom.Matrix{A: 1, C: math.Tan(args[0] * math.Pi / 180), D: 1}
		case "skewY":
			if na != 1 {
				return geom.Identity, false
			}
			t = geom.Matrix{A: 1, B: math.Tan(args[0] * math.Pi / 180), D: 1}
		default:
			return geom.Identity, false
		}
		m = m.Mul(t)
		// Separator: wsp* or comma-wsp between functions; a trailing comma
		// is an error.
		if p.skipCommaWsp() && p.eof() {
			return geom.Identity, false
		}
	}
	if !matrixFinite(m) {
		return geom.Identity, false
	}
	return m, true
}

// rotateDeg returns an exact rotation for multiples of 90° (avoids 1e-17
// noise that breaks axis-aligned fast paths).
func rotateDeg(deg float64) geom.Matrix {
	r := math.Mod(deg, 360)
	if r < 0 {
		r += 360
	}
	switch r {
	case 0:
		return geom.Identity
	case 90:
		return geom.Matrix{A: 0, B: 1, C: -1, D: 0}
	case 180:
		return geom.Matrix{A: -1, B: 0, C: 0, D: -1}
	case 270:
		return geom.Matrix{A: 0, B: -1, C: 1, D: 0}
	}
	return geom.Rotate(deg * math.Pi / 180)
}

func matrixFinite(m geom.Matrix) bool {
	return finite(m.A) && finite(m.B) && finite(m.C) && finite(m.D) && finite(m.E) && finite(m.F)
}

// invertible reports whether m can be inverted (non-degenerate scale).
func invertible(m geom.Matrix) bool {
	d := m.Det()
	return finite(d) && math.Abs(d) > 1e-12
}
