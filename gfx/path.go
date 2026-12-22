// Package gfx is a pure-Go 2D vector graphics library: paths, an exact-area
// anti-aliasing scanline rasterizer, a stroker, paints (solid, gradients,
// patterns), clipping, layers/masks, Porter-Duff compositing and blend modes,
// shadows, and image drawing. It targets the union of what HTML Canvas 2D,
// SVG and CSS painting need.
//
// Pixel storage is *image.RGBA with premultiplied alpha (Go semantics).
// Colors given by callers are straight (non-premultiplied) alpha unless they
// are color.RGBA values, which Go defines as premultiplied.
package gfx

import (
	"math"

	"browser/internal/geom"
)

// Verb is a path command.
type Verb uint8

const (
	VerbMoveTo Verb = iota
	VerbLineTo
	VerbQuadTo
	VerbCubicTo
	VerbClose
)

// pointsPerVerb is the number of points stored for each verb.
var pointsPerVerb = [...]int{1, 1, 2, 3, 0}

// Path is a sequence of subpaths made of lines and Bézier curves. The zero
// value is an empty path ready to use. Arcs are converted to cubic Béziers.
type Path struct {
	verbs []Verb
	pts   []geom.Point
	// start of the current subpath and current point; valid when hasCur.
	start, cur geom.Point
	hasCur     bool
	// needMove is set after Close: the next drawing command starts a new
	// subpath at start (canvas/SVG semantics).
	needMove bool
}

// NewPath returns an empty path.
func NewPath() *Path { return &Path{} }

// Reset empties the path, keeping allocated storage.
func (p *Path) Reset() {
	p.verbs = p.verbs[:0]
	p.pts = p.pts[:0]
	p.hasCur = false
	p.needMove = false
}

// Empty reports whether the path has no drawing commands.
func (p *Path) Empty() bool { return p == nil || len(p.verbs) == 0 }

// Clone returns a deep copy.
func (p *Path) Clone() *Path {
	if p == nil {
		return &Path{}
	}
	q := *p
	q.verbs = append([]Verb(nil), p.verbs...)
	q.pts = append([]geom.Point(nil), p.pts...)
	return &q
}

// CurrentPoint returns the current point and whether there is one.
func (p *Path) CurrentPoint() (geom.Point, bool) {
	if p.needMove {
		return p.start, p.hasCur
	}
	return p.cur, p.hasCur
}

// Verbs returns the verb list (read-only view).
func (p *Path) Verbs() []Verb { return p.verbs }

// Points returns the point list (read-only view).
func (p *Path) Points() []geom.Point { return p.pts }

// Iterate calls fn for every command with its points (MoveTo/LineTo: 1 point,
// QuadTo: 2, CubicTo: 3, Close: 0). The slice must not be retained.
func (p *Path) Iterate(fn func(v Verb, pts []geom.Point)) {
	if p == nil {
		return
	}
	i := 0
	for _, v := range p.verbs {
		n := pointsPerVerb[v]
		fn(v, p.pts[i:i+n])
		i += n
	}
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func finitePt(q geom.Point) bool {
	return finite(q.X) && finite(q.Y)
}

func (p *Path) ensureStart() {
	if p.needMove {
		p.verbs = append(p.verbs, VerbMoveTo)
		p.pts = append(p.pts, p.start)
		p.cur = p.start
		p.needMove = false
	}
}

// MoveTo starts a new subpath at (x, y). Non-finite coordinates are ignored.
func (p *Path) MoveTo(x, y float64) {
	q := geom.Point{X: x, Y: y}
	if !finitePt(q) {
		return
	}
	if n := len(p.verbs); n > 0 && p.verbs[n-1] == VerbMoveTo {
		// Collapse consecutive MoveTos.
		p.pts[len(p.pts)-1] = q
	} else {
		p.verbs = append(p.verbs, VerbMoveTo)
		p.pts = append(p.pts, q)
	}
	p.start, p.cur, p.hasCur, p.needMove = q, q, true, false
}

// LineTo adds a line. Without a current point it acts as MoveTo (canvas
// "ensure there is a subpath" semantics).
func (p *Path) LineTo(x, y float64) {
	q := geom.Point{X: x, Y: y}
	if !finitePt(q) {
		return
	}
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	p.ensureStart()
	p.verbs = append(p.verbs, VerbLineTo)
	p.pts = append(p.pts, q)
	p.cur = q
}

// QuadTo adds a quadratic Bézier.
func (p *Path) QuadTo(cx, cy, x, y float64) {
	c, q := geom.Point{X: cx, Y: cy}, geom.Point{X: x, Y: y}
	if !finitePt(c) || !finitePt(q) {
		return
	}
	if !p.hasCur {
		p.MoveTo(cx, cy)
	}
	p.ensureStart()
	p.verbs = append(p.verbs, VerbQuadTo)
	p.pts = append(p.pts, c, q)
	p.cur = q
}

// CubicTo adds a cubic Bézier.
func (p *Path) CubicTo(c1x, c1y, c2x, c2y, x, y float64) {
	c1, c2, q := geom.Point{X: c1x, Y: c1y}, geom.Point{X: c2x, Y: c2y}, geom.Point{X: x, Y: y}
	if !finitePt(c1) || !finitePt(c2) || !finitePt(q) {
		return
	}
	if !p.hasCur {
		p.MoveTo(c1x, c1y)
	}
	p.ensureStart()
	p.verbs = append(p.verbs, VerbCubicTo)
	p.pts = append(p.pts, c1, c2, q)
	p.cur = q
}

// Close closes the current subpath. The next command starts at the subpath's
// start point.
func (p *Path) Close() {
	if !p.hasCur || p.needMove {
		return
	}
	if n := len(p.verbs); n > 0 && p.verbs[n-1] != VerbClose {
		p.verbs = append(p.verbs, VerbClose)
	}
	p.cur = p.start
	p.needMove = true
}

// Rect adds a closed rectangle subpath (canvas rect()): the current point is
// left at (x, y) in a new subpath.
func (p *Path) Rect(x, y, w, h float64) {
	if !finite(x) || !finite(y) || !finite(w) || !finite(h) {
		return
	}
	p.MoveTo(x, y)
	p.LineTo(x+w, y)
	p.LineTo(x+w, y+h)
	p.LineTo(x, y+h)
	p.Close()
	p.MoveTo(x, y)
}

// CornerRadii holds per-corner elliptical radii in the order top-left,
// top-right, bottom-right, bottom-left. X is the horizontal radius and Y the
// vertical radius (CSS border-radius semantics).
type CornerRadii [4]geom.Point

// UniformRadii returns radii with every corner set to r.
func UniformRadii(r float64) CornerRadii {
	q := geom.Point{X: r, Y: r}
	return CornerRadii{q, q, q, q}
}

// IsZero reports whether all radii are zero.
func (cr CornerRadii) IsZero() bool {
	for _, r := range cr {
		if r.X > 0 && r.Y > 0 {
			return false
		}
	}
	return true
}

// Normalized returns radii scaled down so adjacent radii fit the box of size
// w×h (CSS Backgrounds §5.5 "corner overlap"), with negative values clamped.
func (cr CornerRadii) Normalized(w, h float64) CornerRadii {
	w, h = math.Abs(w), math.Abs(h)
	for i := range cr {
		if !(cr[i].X > 0) || !(cr[i].Y > 0) || !finite(cr[i].X) || !finite(cr[i].Y) {
			cr[i] = geom.Point{}
		}
	}
	f := 1.0
	check := func(sum, side float64) {
		if sum > 0 && sum > side {
			f = math.Min(f, side/sum)
		}
	}
	check(cr[0].X+cr[1].X, w) // top
	check(cr[3].X+cr[2].X, w) // bottom
	check(cr[0].Y+cr[3].Y, h) // left
	check(cr[1].Y+cr[2].Y, h) // right
	if f < 1 {
		for i := range cr {
			cr[i] = cr[i].Mul(f)
		}
	}
	return cr
}

// kappa is the cubic Bézier control distance for a quarter circle.
const kappa = 0.5522847498307936

// RoundRect adds a rounded rectangle with per-corner elliptical radii. Radii
// are normalized to fit (CSS rules). Negative width/height flip the rectangle
// (and its radii) like canvas roundRect. The subpath is drawn clockwise (in
// y-down space) starting at the top-left corner's end on the top edge, and
// the current point is left at (x, y) in a new subpath.
func (p *Path) RoundRect(x, y, w, h float64, radii CornerRadii) {
	if !finite(x) || !finite(y) || !finite(w) || !finite(h) {
		return
	}
	if w < 0 {
		x += w
		w = -w
		radii[0], radii[1] = radii[1], radii[0]
		radii[3], radii[2] = radii[2], radii[3]
	}
	if h < 0 {
		y += h
		h = -h
		radii[0], radii[3] = radii[3], radii[0]
		radii[1], radii[2] = radii[2], radii[1]
	}
	r := radii.Normalized(w, h)
	if r.IsZero() {
		p.Rect(x, y, w, h)
		return
	}
	tl, tr, br, bl := r[0], r[1], r[2], r[3]
	k := 1 - kappa
	p.MoveTo(x+tl.X, y)
	p.LineTo(x+w-tr.X, y)
	if tr.X > 0 && tr.Y > 0 {
		p.CubicTo(x+w-tr.X*k, y, x+w, y+tr.Y*k, x+w, y+tr.Y)
	}
	p.LineTo(x+w, y+h-br.Y)
	if br.X > 0 && br.Y > 0 {
		p.CubicTo(x+w, y+h-br.Y*k, x+w-br.X*k, y+h, x+w-br.X, y+h)
	}
	p.LineTo(x+bl.X, y+h)
	if bl.X > 0 && bl.Y > 0 {
		p.CubicTo(x+bl.X*k, y+h, x, y+h-bl.Y*k, x, y+h-bl.Y)
	}
	p.LineTo(x, y+tl.Y)
	if tl.X > 0 && tl.Y > 0 {
		p.CubicTo(x, y+tl.Y*k, x+tl.X*k, y, x+tl.X, y)
	}
	p.Close()
	p.MoveTo(x, y)
}

// Circle adds a full circle subpath (convenience for SVG <circle>).
func (p *Path) Circle(cx, cy, r float64) {
	p.EllipseShape(cx, cy, r, r)
}

// EllipseShape adds a closed axis-aligned ellipse subpath starting at
// (cx+rx, cy) and going clockwise in y-down space (SVG <ellipse> order).
func (p *Path) EllipseShape(cx, cy, rx, ry float64) {
	if !(rx > 0) || !(ry > 0) || !finite(cx) || !finite(cy) || !finite(rx) || !finite(ry) {
		return
	}
	kx, ky := rx*kappa, ry*kappa
	p.MoveTo(cx+rx, cy)
	p.CubicTo(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry)
	p.CubicTo(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy)
	p.CubicTo(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry)
	p.CubicTo(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy)
	p.Close()
}

// Append adds all subpaths of q (optionally transformed by m) to p.
func (p *Path) Append(q *Path, m geom.Matrix) {
	if q == nil {
		return
	}
	ident := m.IsIdentity()
	tr := func(pt geom.Point) geom.Point {
		if ident {
			return pt
		}
		return m.Apply(pt)
	}
	i := 0
	for _, v := range q.verbs {
		switch v {
		case VerbMoveTo:
			a := tr(q.pts[i])
			p.MoveTo(a.X, a.Y)
		case VerbLineTo:
			a := tr(q.pts[i])
			p.LineTo(a.X, a.Y)
		case VerbQuadTo:
			a, b := tr(q.pts[i]), tr(q.pts[i+1])
			p.QuadTo(a.X, a.Y, b.X, b.Y)
		case VerbCubicTo:
			a, b, c := tr(q.pts[i]), tr(q.pts[i+1]), tr(q.pts[i+2])
			p.CubicTo(a.X, a.Y, b.X, b.Y, c.X, c.Y)
		case VerbClose:
			p.Close()
		}
		i += pointsPerVerb[v]
	}
}

// Transform transforms the path in place by m.
func (p *Path) Transform(m geom.Matrix) {
	if m.IsIdentity() {
		return
	}
	for i := range p.pts {
		p.pts[i] = m.Apply(p.pts[i])
	}
	p.start = m.Apply(p.start)
	p.cur = m.Apply(p.cur)
}

// Transformed returns a transformed copy.
func (p *Path) Transformed(m geom.Matrix) *Path {
	q := p.Clone()
	q.Transform(m)
	return q
}

// Bounds returns the exact bounding box of the path geometry (curve extrema
// are computed, not just control points). Empty path → zero Rect.
func (p *Path) Bounds() geom.Rect {
	if p == nil || len(p.pts) == 0 {
		return geom.Rect{}
	}
	b := geom.Rect{Min: geom.Point{X: math.Inf(1), Y: math.Inf(1)}, Max: geom.Point{X: math.Inf(-1), Y: math.Inf(-1)}}
	add := func(q geom.Point) {
		b.Min.X = math.Min(b.Min.X, q.X)
		b.Min.Y = math.Min(b.Min.Y, q.Y)
		b.Max.X = math.Max(b.Max.X, q.X)
		b.Max.Y = math.Max(b.Max.Y, q.Y)
	}
	var cur geom.Point
	i := 0
	for _, v := range p.verbs {
		switch v {
		case VerbMoveTo, VerbLineTo:
			cur = p.pts[i]
			add(cur)
		case VerbQuadTo:
			c, e := p.pts[i], p.pts[i+1]
			add(e)
			for _, t := range quadExtrema(cur, c, e) {
				add(evalQuad(cur, c, e, t))
			}
			cur = e
		case VerbCubicTo:
			c1, c2, e := p.pts[i], p.pts[i+1], p.pts[i+2]
			add(e)
			var ts [4]float64
			for _, t := range cubicExtrema(cur, c1, c2, e, ts[:0]) {
				add(evalCubic(cur, c1, c2, e, t))
			}
			cur = e
		}
		i += pointsPerVerb[v]
	}
	return b
}

// ControlBounds returns the bounding box of all points including control points.
func (p *Path) ControlBounds() geom.Rect {
	if p == nil || len(p.pts) == 0 {
		return geom.Rect{}
	}
	b := geom.Rect{Min: p.pts[0], Max: p.pts[0]}
	for _, q := range p.pts[1:] {
		b.Min.X = math.Min(b.Min.X, q.X)
		b.Min.Y = math.Min(b.Min.Y, q.Y)
		b.Max.X = math.Max(b.Max.X, q.X)
		b.Max.Y = math.Max(b.Max.Y, q.Y)
	}
	return b
}

func evalQuad(p0, p1, p2 geom.Point, t float64) geom.Point {
	mt := 1 - t
	return geom.Point{
		X: mt*mt*p0.X + 2*mt*t*p1.X + t*t*p2.X,
		Y: mt*mt*p0.Y + 2*mt*t*p1.Y + t*t*p2.Y,
	}
}

func evalCubic(p0, p1, p2, p3 geom.Point, t float64) geom.Point {
	mt := 1 - t
	a, b, c, d := mt*mt*mt, 3*mt*mt*t, 3*mt*t*t, t*t*t
	return geom.Point{
		X: a*p0.X + b*p1.X + c*p2.X + d*p3.X,
		Y: a*p0.Y + b*p1.Y + c*p2.Y + d*p3.Y,
	}
}

func quadExtrema(p0, p1, p2 geom.Point) []float64 {
	var out []float64
	for _, d := range [2][3]float64{{p0.X, p1.X, p2.X}, {p0.Y, p1.Y, p2.Y}} {
		den := d[0] - 2*d[1] + d[2]
		if den != 0 {
			t := (d[0] - d[1]) / den
			if t > 0 && t < 1 {
				out = append(out, t)
			}
		}
	}
	return out
}

func cubicExtrema(p0, p1, p2, p3 geom.Point, out []float64) []float64 {
	for _, d := range [2][4]float64{{p0.X, p1.X, p2.X, p3.X}, {p0.Y, p1.Y, p2.Y, p3.Y}} {
		// derivative: 3[(b-a)(1-t)^2 + 2(c-b)t(1-t) + (d-c)t^2]
		a := -d[0] + 3*d[1] - 3*d[2] + d[3]
		b := 2 * (d[0] - 2*d[1] + d[2])
		c := d[1] - d[0]
		out = solveQuadratic(a, b, c, out)
	}
	return out
}

// solveQuadratic appends roots of a t² + b t + c = 0 in (0,1).
func solveQuadratic(a, b, c float64, out []float64) []float64 {
	add := func(t float64) {
		if t > 0 && t < 1 {
			out = append(out, t)
		}
	}
	if math.Abs(a) < 1e-12 {
		if b != 0 {
			add(-c / b)
		}
		return out
	}
	disc := b*b - 4*a*c
	if disc < 0 {
		return out
	}
	sq := math.Sqrt(disc)
	add((-b + sq) / (2 * a))
	add((-b - sq) / (2 * a))
	return out
}

// SubpathCount returns the number of subpaths.
func (p *Path) SubpathCount() int {
	n := 0
	for _, v := range p.verbs {
		if v == VerbMoveTo {
			n++
		}
	}
	return n
}

// Reversed returns a path with every subpath reversed (useful for building
// holes with nonzero fills). Closed subpaths stay closed.
func (p *Path) Reversed() *Path {
	out := &Path{}
	type seg struct {
		v   Verb
		pts []geom.Point // control points + end, starting point implied
	}
	i := 0
	var start geom.Point
	var segs []seg
	closed := false
	flush := func() {
		if len(segs) == 0 {
			closed = false
			return
		}
		// end point of the subpath
		last := segs[len(segs)-1].pts
		end := last[len(last)-1]
		out.MoveTo(end.X, end.Y)
		for k := len(segs) - 1; k >= 0; k-- {
			s := segs[k]
			var prev geom.Point
			if k == 0 {
				prev = start
			} else {
				pp := segs[k-1].pts
				prev = pp[len(pp)-1]
			}
			switch s.v {
			case VerbLineTo:
				out.LineTo(prev.X, prev.Y)
			case VerbQuadTo:
				out.QuadTo(s.pts[0].X, s.pts[0].Y, prev.X, prev.Y)
			case VerbCubicTo:
				out.CubicTo(s.pts[1].X, s.pts[1].Y, s.pts[0].X, s.pts[0].Y, prev.X, prev.Y)
			}
		}
		if closed {
			out.Close()
		}
		segs = segs[:0]
		closed = false
	}
	for _, v := range p.verbs {
		n := pointsPerVerb[v]
		switch v {
		case VerbMoveTo:
			flush()
			start = p.pts[i]
		case VerbClose:
			closed = true
			flush()
		default:
			segs = append(segs, seg{v, p.pts[i : i+n]})
		}
		i += n
	}
	flush()
	return out
}
