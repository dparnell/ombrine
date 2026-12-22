package svg

import (
	"math"

	"browser/gfx"
	"browser/internal/geom"
)

// segKind is the kind of an original path segment (kept for markers).
type segKind uint8

const (
	segMove segKind = iota
	segLine
	segCurve // cubic, quadratic or arc
	segClose
)

// pathSeg is one segment of path data in absolute coordinates, with the
// tangent directions at both ends (unnormalized; zero when degenerate).
type pathSeg struct {
	kind   segKind
	p0, p1 geom.Point
	t0, t1 geom.Point
	// k0, k1 are the signed curvatures at both ends (curves only; the
	// sign follows cross(B', B'')), used by stroke-linejoin: arcs.
	k0, k1 float64
}

// pathData is parsed path data.
type pathData struct {
	path *gfx.Path
	segs []pathSeg
	// errAt is the byte offset of the first error, or -1.
	errAt int
}

// maxPathSegments bounds the work done for a single path attribute.
const maxPathSegments = 4 << 20

// parsePathData parses SVG path data (SVG 2 §9.3 grammar). On error the
// path contains everything up to the last complete segment before the
// error, as the error-handling rules require.
func parsePathData(d string) *pathData {
	pd := &pathData{path: gfx.NewPath(), errAt: -1}
	p := scanner{s: d}
	path := pd.path
	var cur, start geom.Point // current point and subpath start
	var lastCtrl geom.Point   // last control point for S/T reflection
	var prevCmd byte
	haveSub := false

	addSeg := func(s pathSeg) {
		if len(pd.segs) < maxPathSegments {
			pd.segs = append(pd.segs, s)
		}
	}
	fail := func() *pathData {
		pd.errAt = p.i
		return pd
	}

	p.skipWsp()
	if p.eof() {
		return pd
	}
	count := 0
	var cmd byte
	for {
		p.skipWsp()
		if p.eof() {
			break
		}
		c := p.peek()
		implicit := false
		if isCmd(c) {
			cmd = c
			p.i++
		} else if cmd != 0 && cmd != 'z' && cmd != 'Z' && (c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9')) {
			implicit = true
			// Implicit repetition: after a moveto, extra pairs are linetos.
			if cmd == 'M' {
				cmd = 'L'
			} else if cmd == 'm' {
				cmd = 'l'
			}
		} else {
			return fail()
		}
		_ = implicit
		p.skipWsp()
		if prevCmd == 0 && cmd != 'M' && cmd != 'm' {
			return fail()
		}
		count++
		if count > maxPathSegments {
			return fail()
		}
		rel := cmd >= 'a'
		var base geom.Point
		if rel {
			base = cur
		}
		up := cmd &^ 0x20 // uppercase
		switch up {
		case 'Z':
			if haveSub {
				addSeg(pathSeg{kind: segClose, p0: cur, p1: start, t0: start.Sub(cur), t1: start.Sub(cur)})
				path.Close()
				cur = start
			}
			lastCtrl = cur
			prevCmd = 'Z'
			// A number directly after Z is an error (Z takes no arguments).
			p.skipWsp()
			if !p.eof() && !isCmd(p.peek()) {
				return fail()
			}
			continue
		case 'M':
			pt, ok := p.pair()
			if !ok {
				return fail()
			}
			pt = pt.Add(base)
			path.MoveTo(pt.X, pt.Y)
			cur, start, lastCtrl = pt, pt, pt
			haveSub = true
			addSeg(pathSeg{kind: segMove, p0: pt, p1: pt})
		case 'L':
			pt, ok := p.pair()
			if !ok {
				return fail()
			}
			pt = pt.Add(base)
			path.LineTo(pt.X, pt.Y)
			addSeg(pathSeg{kind: segLine, p0: cur, p1: pt, t0: pt.Sub(cur), t1: pt.Sub(cur)})
			cur, lastCtrl = pt, pt
		case 'H', 'V':
			v, ok := p.number()
			if !ok {
				return fail()
			}
			pt := cur
			if up == 'H' {
				pt.X = v
				if rel {
					pt.X += cur.X
				}
			} else {
				pt.Y = v
				if rel {
					pt.Y += cur.Y
				}
			}
			path.LineTo(pt.X, pt.Y)
			addSeg(pathSeg{kind: segLine, p0: cur, p1: pt, t0: pt.Sub(cur), t1: pt.Sub(cur)})
			cur, lastCtrl = pt, pt
		case 'C', 'S':
			var c1 geom.Point
			if up == 'C' {
				a, ok := p.pair()
				if !ok {
					return fail()
				}
				c1 = a.Add(base)
				if !p.sep() {
					return fail()
				}
			} else {
				if pu := prevCmd &^ 0x20; pu == 'C' || pu == 'S' {
					c1 = cur.Mul(2).Sub(lastCtrl)
				} else {
					c1 = cur
				}
			}
			c2, ok := p.pair()
			if !ok {
				return fail()
			}
			if !p.sep() {
				return fail()
			}
			pt, ok := p.pair()
			if !ok {
				return fail()
			}
			c2, pt = c2.Add(base), pt.Add(base)
			path.CubicTo(c1.X, c1.Y, c2.X, c2.Y, pt.X, pt.Y)
			addSeg(pathSeg{kind: segCurve, p0: cur, p1: pt, t0: tangentStart(cur, c1, c2, pt), t1: tangentEnd(cur, c1, c2, pt),
				k0: cubicCurvature(cur, c1, c2, pt, false), k1: cubicCurvature(cur, c1, c2, pt, true)})
			cur, lastCtrl = pt, c2
		case 'Q', 'T':
			var q geom.Point
			if up == 'Q' {
				a, ok := p.pair()
				if !ok {
					return fail()
				}
				q = a.Add(base)
				if !p.sep() {
					return fail()
				}
			} else {
				if pu := prevCmd &^ 0x20; pu == 'Q' || pu == 'T' {
					q = cur.Mul(2).Sub(lastCtrl)
				} else {
					q = cur
				}
			}
			pt, ok := p.pair()
			if !ok {
				return fail()
			}
			pt = pt.Add(base)
			path.QuadTo(q.X, q.Y, pt.X, pt.Y)
			qc1, qc2 := cur.Add(q.Sub(cur).Mul(2.0/3)), pt.Add(q.Sub(pt).Mul(2.0/3))
			addSeg(pathSeg{kind: segCurve, p0: cur, p1: pt, t0: tangentStart(cur, q, q, pt), t1: tangentEnd(cur, q, q, pt),
				k0: cubicCurvature(cur, qc1, qc2, pt, false), k1: cubicCurvature(cur, qc1, qc2, pt, true)})
			cur, lastCtrl = pt, q
		case 'A':
			rx, ok := p.number()
			if !ok || !p.sep() {
				return fail()
			}
			ry, ok := p.number()
			if !ok || !p.sep() {
				return fail()
			}
			rot, ok := p.number()
			if !ok || !p.sep() {
				return fail()
			}
			large, ok := p.flag()
			if !ok {
				return fail()
			}
			p.skipCommaWsp()
			sweep, ok := p.flag()
			if !ok {
				return fail()
			}
			p.skipCommaWsp()
			pt, ok := p.pair()
			if !ok {
				return fail()
			}
			pt = pt.Add(base)
			t0, t1, k0, k1 := arcSegment(path, cur, math.Abs(rx), math.Abs(ry), rot, large, sweep, pt)
			addSeg(pathSeg{kind: segCurve, p0: cur, p1: pt, t0: t0, t1: t1, k0: k0, k1: k1})
			cur, lastCtrl = pt, pt
		}
		prevCmd = cmd
		// Optional comma between argument groups; a trailing comma before a
		// command letter or the end is an error.
		if p.skipCommaWsp() {
			if p.eof() || isCmd(p.peek()) {
				return fail()
			}
		}
	}
	return pd
}

// pair parses "number comma-wsp? number".
func (p *scanner) pair() (geom.Point, bool) {
	x, ok := p.number()
	if !ok {
		return geom.Point{}, false
	}
	p.skipCommaWsp()
	y, ok := p.number()
	if !ok {
		return geom.Point{}, false
	}
	return geom.Point{X: x, Y: y}, true
}

// sep skips an optional comma-wsp between arguments. It always succeeds
// (kept as a function so argument parsing reads uniformly).
func (p *scanner) sep() bool {
	p.skipCommaWsp()
	return true
}

func isCmd(c byte) bool {
	switch c {
	case 'M', 'm', 'Z', 'z', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a':
		return true
	}
	return false
}

// tangentStart returns the start direction of a cubic, skipping coincident
// control points (SVG "direction of a path segment").
func tangentStart(p0, c1, c2, p1 geom.Point) geom.Point {
	if d := c1.Sub(p0); !isZeroVec(d) {
		return d
	}
	if d := c2.Sub(p0); !isZeroVec(d) {
		return d
	}
	return p1.Sub(p0)
}

func tangentEnd(p0, c1, c2, p1 geom.Point) geom.Point {
	if d := p1.Sub(c2); !isZeroVec(d) {
		return d
	}
	if d := p1.Sub(c1); !isZeroVec(d) {
		return d
	}
	return p1.Sub(p0)
}

func isZeroVec(v geom.Point) bool { return math.Abs(v.X) < 1e-12 && math.Abs(v.Y) < 1e-12 }

// cubicCurvature returns the signed curvature of a cubic at its start
// (end=false) or end.
func cubicCurvature(p0, c1, c2, p1 geom.Point, end bool) float64 {
	var d1, d2 geom.Point
	if !end {
		d1 = c1.Sub(p0).Mul(3)
		d2 = p0.Sub(c1.Mul(2)).Add(c2).Mul(6)
	} else {
		d1 = p1.Sub(c2).Mul(3)
		d2 = c1.Sub(c2.Mul(2)).Add(p1).Mul(6)
	}
	l := math.Hypot(d1.X, d1.Y)
	if l < 1e-9 {
		return 0
	}
	k := (d1.X*d2.Y - d1.Y*d2.X) / (l * l * l)
	if !finite(k) {
		return 0
	}
	return k
}

// arcSegment appends an SVG arc to path and returns its end tangents and
// curvatures.
func arcSegment(path *gfx.Path, cur geom.Point, rx, ry, rot float64, large, sweep bool, pt geom.Point) (t0, t1 geom.Point, k0, k1 float64) {
	if cur.Eq(pt) {
		// Omitted entirely per spec (F.6.2): no segment drawn.
		return geom.Point{}, geom.Point{}, 0, 0
	}
	if rx == 0 || ry == 0 {
		path.LineTo(pt.X, pt.Y)
		return pt.Sub(cur), pt.Sub(cur), 0, 0
	}
	// Build the arc separately to read its first/last control points.
	tmp := gfx.NewPath()
	tmp.MoveTo(cur.X, cur.Y)
	tmp.ArcToSVG(rx, ry, rot, large, sweep, pt.X, pt.Y)
	first := true
	tmp.Iterate(func(v gfx.Verb, pts []geom.Point) {
		switch v {
		case gfx.VerbCubicTo:
			if first {
				t0 = tangentStart(cur, pts[0], pts[1], pts[2])
				k0 = cubicCurvature(cur, pts[0], pts[1], pts[2], false)
				first = false
			}
			t1 = tangentEnd(cur, pts[0], pts[1], pts[2])
			k1 = cubicCurvature(cur, pts[0], pts[1], pts[2], true)
			cur = pts[2]
		case gfx.VerbLineTo:
			if first {
				t0 = pts[0].Sub(cur)
				first = false
			}
			t1 = pts[0].Sub(cur)
			cur = pts[0]
		}
	})
	path.ArcToSVG(rx, ry, rot, large, sweep, pt.X, pt.Y)
	return t0, t1, k0, k1
}
