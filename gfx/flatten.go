package gfx

import (
	"math"

	"browser/internal/geom"
)

// maxCurveSegments bounds the subdivision of a single curve.
const maxCurveSegments = 4096

// DefaultTolerance is the flattening tolerance in device pixels.
const DefaultTolerance = 0.03

// maxScale returns the largest singular value of the linear part of m: the
// maximum factor by which m stretches a vector.
func maxScale(m geom.Matrix) float64 {
	a, b, c, d := m.A, m.B, m.C, m.D
	s1 := a*a + b*b + c*c + d*d
	det := a*d - b*c
	disc := s1*s1 - 4*det*det
	if disc < 0 {
		disc = 0
	}
	v := math.Sqrt((s1 + math.Sqrt(disc)) / 2)
	if !finite(v) {
		return 1
	}
	return v
}

// segmentsForQuad returns the number of line segments needed to flatten the
// quadratic within tol (Wang's formula).
func segmentsForQuad(p0, p1, p2 geom.Point, tol float64) int {
	ddx := p0.X - 2*p1.X + p2.X
	ddy := p0.Y - 2*p1.Y + p2.Y
	dd := math.Hypot(ddx, ddy)
	n := math.Ceil(math.Sqrt(dd / (4 * tol)))
	return clampSegs(n)
}

func segmentsForCubic(p0, p1, p2, p3 geom.Point, tol float64) int {
	d1 := math.Hypot(p0.X-2*p1.X+p2.X, p0.Y-2*p1.Y+p2.Y)
	d2 := math.Hypot(p1.X-2*p2.X+p3.X, p1.Y-2*p2.Y+p3.Y)
	dd := math.Max(d1, d2)
	n := math.Ceil(math.Sqrt(0.75 * dd / tol))
	return clampSegs(n)
}

func clampSegs(n float64) int {
	if !(n >= 1) { // also catches NaN
		return 1
	}
	if n > maxCurveSegments {
		return maxCurveSegments
	}
	return int(n)
}

// flattenFill walks p transformed by m and calls line for every edge in
// device space, implicitly closing each subpath. Curves whose control
// polygon lies outside cull (if non-empty) are replaced by their chord, which
// yields identical winding inside cull.
func flattenFill(p *Path, m geom.Matrix, tol float64, cull geom.Rect, line func(a, b geom.Point)) {
	if p == nil {
		return
	}
	doCull := !cull.Empty()
	outside := func(pts ...geom.Point) bool {
		if !doCull {
			return false
		}
		minX, minY, maxX, maxY := pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
		for _, q := range pts[1:] {
			minX = math.Min(minX, q.X)
			minY = math.Min(minY, q.Y)
			maxX = math.Max(maxX, q.X)
			maxY = math.Max(maxY, q.Y)
		}
		return maxY <= cull.Min.Y || minY >= cull.Max.Y || minX >= cull.Max.X || maxX <= cull.Min.X
	}
	var start, cur geom.Point
	open := false
	i := 0
	for _, v := range p.verbs {
		switch v {
		case VerbMoveTo:
			if open && !cur.Eq(start) {
				line(cur, start)
			}
			start = m.Apply(p.pts[i])
			cur = start
			open = true
		case VerbLineTo:
			q := m.Apply(p.pts[i])
			line(cur, q)
			cur = q
		case VerbQuadTo:
			c, e := m.Apply(p.pts[i]), m.Apply(p.pts[i+1])
			if outside(cur, c, e) {
				line(cur, e)
			} else {
				n := segmentsForQuad(cur, c, e, tol)
				prev := cur
				for k := 1; k < n; k++ {
					q := evalQuad(cur, c, e, float64(k)/float64(n))
					line(prev, q)
					prev = q
				}
				line(prev, e)
			}
			cur = e
		case VerbCubicTo:
			c1, c2, e := m.Apply(p.pts[i]), m.Apply(p.pts[i+1]), m.Apply(p.pts[i+2])
			if outside(cur, c1, c2, e) {
				line(cur, e)
			} else {
				n := segmentsForCubic(cur, c1, c2, e, tol)
				prev := cur
				for k := 1; k < n; k++ {
					q := evalCubic(cur, c1, c2, e, float64(k)/float64(n))
					line(prev, q)
					prev = q
				}
				line(prev, e)
			}
			cur = e
		case VerbClose:
			if open && !cur.Eq(start) {
				line(cur, start)
			}
			cur = start
		}
		i += pointsPerVerb[v]
	}
	if open && !cur.Eq(start) {
		line(cur, start)
	}
}

// polyline is a flattened subpath. smooth[i] reports that vertex i lies in
// the interior of a curve (so the stroker uses a round join there instead of
// the style's join).
type polyline struct {
	pts    []geom.Point
	smooth []bool
	closed bool
	dir    geom.Point // direction hint for zero-length pieces (square caps)
}

// flattenPolylines flattens p (transformed by m) into polylines with
// tolerance tol (in the output space).
func flattenPolylines(p *Path, m geom.Matrix, tol float64) []polyline {
	var out []polyline
	var cur polyline
	var last geom.Point
	flush := func(closed bool) {
		if len(cur.pts) > 0 {
			cur.closed = closed
			out = append(out, cur)
		}
		cur = polyline{}
	}
	add := func(q geom.Point, smooth bool) {
		cur.pts = append(cur.pts, q)
		cur.smooth = append(cur.smooth, smooth)
		last = q
	}
	i := 0
	for _, v := range p.verbs {
		switch v {
		case VerbMoveTo:
			flush(false)
			add(m.Apply(p.pts[i]), false)
		case VerbLineTo:
			add(m.Apply(p.pts[i]), false)
		case VerbQuadTo:
			c, e := m.Apply(p.pts[i]), m.Apply(p.pts[i+1])
			n := segmentsForQuad(last, c, e, tol)
			s := last
			for k := 1; k < n; k++ {
				add(evalQuad(s, c, e, float64(k)/float64(n)), true)
			}
			add(e, false)
		case VerbCubicTo:
			c1, c2, e := m.Apply(p.pts[i]), m.Apply(p.pts[i+1]), m.Apply(p.pts[i+2])
			n := segmentsForCubic(last, c1, c2, e, tol)
			s := last
			for k := 1; k < n; k++ {
				add(evalCubic(s, c1, c2, e, float64(k)/float64(n)), true)
			}
			add(e, false)
		case VerbClose:
			flush(true)
		}
		i += pointsPerVerb[v]
	}
	flush(false)
	return out
}

// Flatten returns the path as polylines (one per subpath) in path
// coordinates with the given tolerance. closed[i] reports whether subpath i
// was explicitly closed.
func (p *Path) Flatten(tolerance float64) (polys [][]geom.Point, closed []bool) {
	if !(tolerance > 0) {
		tolerance = DefaultTolerance
	}
	for _, pl := range flattenPolylines(p, geom.Identity, tolerance) {
		polys = append(polys, pl.pts)
		closed = append(closed, pl.closed)
	}
	return
}

// Length returns the total arc length of the path (closing segments of
// closed subpaths included), measured on a flattening with the given
// tolerance (≤0 means a fine default).
func (p *Path) Length(tolerance float64) float64 {
	if !(tolerance > 0) {
		tolerance = 0.01
	}
	total := 0.0
	for _, pl := range flattenPolylines(p, geom.Identity, tolerance) {
		total += polyLen(pl.pts, pl.closed)
	}
	return total
}

func polyLen(pts []geom.Point, closed bool) float64 {
	l := 0.0
	for i := 1; i < len(pts); i++ {
		l += pts[i].Sub(pts[i-1]).Len()
	}
	if closed && len(pts) > 1 {
		l += pts[0].Sub(pts[len(pts)-1]).Len()
	}
	return l
}

// PointAtLength returns the point at distance d along the path and the
// tangent angle (radians) there; ok is false if the path is empty. d is
// clamped to [0, Length]. Used for SVG textPath and markers.
func (p *Path) PointAtLength(d, tolerance float64) (pt geom.Point, angle float64, ok bool) {
	if !(tolerance > 0) {
		tolerance = 0.01
	}
	if d < 0 || !finite(d) {
		d = 0
	}
	var lastPt geom.Point
	var lastAng float64
	for _, pl := range flattenPolylines(p, geom.Identity, tolerance) {
		pts := pl.pts
		if pl.closed && len(pts) > 1 {
			pts = append(pts[:len(pts):len(pts)], pts[0])
		}
		if len(pts) == 1 && !ok {
			lastPt, ok = pts[0], true
		}
		for i := 1; i < len(pts); i++ {
			seg := pts[i].Sub(pts[i-1])
			l := seg.Len()
			if l == 0 {
				continue
			}
			ang := math.Atan2(seg.Y, seg.X)
			if d <= l {
				return pts[i-1].Add(seg.Mul(d / l)), ang, true
			}
			d -= l
			lastPt, lastAng, ok = pts[i], ang, true
		}
	}
	return lastPt, lastAng, ok
}

// Contains reports whether pt is inside the filled path under rule.
func (p *Path) Contains(pt geom.Point, rule FillRule) bool {
	if p == nil || !finitePt(pt) {
		return false
	}
	b := p.ControlBounds()
	if pt.X < b.Min.X || pt.X > b.Max.X || pt.Y < b.Min.Y || pt.Y > b.Max.Y {
		return false
	}
	size := math.Max(b.W(), b.H())
	tol := math.Max(size*1e-4, 1e-3)
	tol = math.Min(tol, 0.05)
	w := 0
	onEdge := false
	flattenFill(p, geom.Identity, tol, geom.Rect{}, func(a, c geom.Point) {
		// winding via crossing of horizontal ray to +x
		if a.Y == c.Y {
			if a.Y == pt.Y && pt.X >= math.Min(a.X, c.X) && pt.X <= math.Max(a.X, c.X) {
				onEdge = true
			}
			return
		}
		dir := 1
		lo, hi := a, c
		if a.Y > c.Y {
			lo, hi = c, a
			dir = -1
		}
		if pt.Y < lo.Y || pt.Y >= hi.Y {
			if pt.Y == hi.Y {
				x := hi.X
				if x == pt.X {
					onEdge = true
				}
			}
			return
		}
		x := lo.X + (pt.Y-lo.Y)*(hi.X-lo.X)/(hi.Y-lo.Y)
		if x == pt.X {
			onEdge = true
		}
		if x > pt.X {
			w += dir
		}
	})
	if onEdge {
		return true
	}
	if rule == EvenOdd {
		return w&1 != 0
	}
	return w != 0
}
