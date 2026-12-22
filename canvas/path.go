package canvas

import (
	"math"

	"browser/gfx"
	"browser/internal/geom"
)

// Radius is one roundRect radius: a number r is {r, r}; a DOMPointInit is
// {x, y}.
type Radius struct{ X, Y float64 }

// R returns the uniform radius {r, r}.
func R(r float64) Radius { return Radius{r, r} }

// builder appends canvas path commands given in user space to a gfx.Path
// whose coordinates are m·user (device space for the default path, identity
// for Path2D objects).
type builder struct {
	p *gfx.Path
	m geom.Matrix
}

func (b builder) tr(x, y float64) geom.Point {
	if b.m == geom.Identity {
		return geom.Point{X: x, Y: y}
	}
	return b.m.Apply(geom.Point{X: x, Y: y})
}

func (b builder) full(extra int) bool { return len(b.p.Points())+extra > maxPathPoints }

func near(a, b geom.Point) bool {
	tol := 1e-9 * (1 + math.Max(math.Abs(a.X)+math.Abs(a.Y), math.Abs(b.X)+math.Abs(b.Y)))
	return math.Abs(a.X-b.X) <= tol && math.Abs(a.Y-b.Y) <= tol
}

func (b builder) moveTo(x, y float64) {
	if !allFinite(x, y) || b.full(1) {
		return
	}
	q := b.tr(x, y)
	b.p.MoveTo(q.X, q.Y)
}

func (b builder) lineTo(x, y float64) {
	if !allFinite(x, y) || b.full(2) {
		return
	}
	if _, ok := b.p.CurrentPoint(); !ok {
		b.moveTo(x, y) // ensure there is a subpath
	}
	q := b.tr(x, y)
	b.p.LineTo(q.X, q.Y)
}

func (b builder) quadTo(cx, cy, x, y float64) {
	if !allFinite(cx, cy, x, y) || b.full(3) {
		return
	}
	if _, ok := b.p.CurrentPoint(); !ok {
		b.moveTo(cx, cy)
	}
	c, q := b.tr(cx, cy), b.tr(x, y)
	b.p.QuadTo(c.X, c.Y, q.X, q.Y)
}

func (b builder) cubicTo(c1x, c1y, c2x, c2y, x, y float64) {
	if !allFinite(c1x, c1y, c2x, c2y, x, y) || b.full(4) {
		return
	}
	if _, ok := b.p.CurrentPoint(); !ok {
		b.moveTo(c1x, c1y)
	}
	c1, c2, q := b.tr(c1x, c1y), b.tr(c2x, c2y), b.tr(x, y)
	b.p.CubicTo(c1.X, c1.Y, c2.X, c2.Y, q.X, q.Y)
}

func (b builder) closePath() { b.p.Close() }

// splice appends tmp (user space) transformed by m. With connect, a leading
// MoveTo becomes a line from the current point (omitted when it coincides).
func (b builder) splice(tmp *gfx.Path, connect bool) {
	if b.full(len(tmp.Points()) + 1) {
		return
	}
	first := true
	tmp.Iterate(func(v gfx.Verb, pts []geom.Point) {
		q := make([]geom.Point, len(pts))
		for i, p := range pts {
			q[i] = b.tr(p.X, p.Y)
		}
		switch v {
		case gfx.VerbMoveTo:
			cur, ok := b.p.CurrentPoint()
			if first && connect && ok {
				if !near(cur, q[0]) {
					b.p.LineTo(q[0].X, q[0].Y)
				}
			} else {
				b.p.MoveTo(q[0].X, q[0].Y)
			}
		case gfx.VerbLineTo:
			b.p.LineTo(q[0].X, q[0].Y)
		case gfx.VerbQuadTo:
			b.p.QuadTo(q[0].X, q[0].Y, q[1].X, q[1].Y)
		case gfx.VerbCubicTo:
			b.p.CubicTo(q[0].X, q[0].Y, q[1].X, q[1].Y, q[2].X, q[2].Y)
		case gfx.VerbClose:
			b.p.Close()
		}
		first = false
	})
}

// arcTo implements arcTo(); the caller validated the radius and that m is
// invertible.
func (b builder) arcTo(x1, y1, x2, y2, r float64) {
	if !allFinite(x1, y1, x2, y2, r) || b.full(30) {
		return
	}
	cur, ok := b.p.CurrentPoint()
	if !ok {
		b.moveTo(x1, y1)
		cur, _ = b.p.CurrentPoint()
	}
	p0 := cur
	if b.m != geom.Identity {
		inv, ok := b.m.Invert()
		if !ok {
			return
		}
		p0 = inv.Apply(cur)
	}
	p1 := geom.Point{X: x1, Y: y1}
	p2 := geom.Point{X: x2, Y: y2}
	// Degenerate cases: coincident points or zero radius → straight line
	// to (x1, y1). Collinear points are handled by gfx (also a line).
	if near(p0, p1) || p1.Eq(p2) || r == 0 {
		b.lineTo(x1, y1)
		return
	}
	tmp := &gfx.Path{}
	tmp.MoveTo(p0.X, p0.Y)
	tmp.ArcTo(x1, y1, x2, y2, r)
	b.splice(tmp, true)
}

func (b builder) ellipse(x, y, rx, ry, rot, a0, a1 float64, ccw bool) {
	if b.full(30) {
		return
	}
	tmp := &gfx.Path{}
	tmp.Ellipse(x, y, rx, ry, rot, a0, a1, ccw)
	b.splice(tmp, true)
}

func (b builder) rect(x, y, w, h float64) {
	if !allFinite(x, y, w, h) || b.full(6) {
		return
	}
	b.moveTo(x, y)
	b.lineTo(x+w, y)
	b.lineTo(x+w, y+h)
	b.lineTo(x, y+h)
	b.closePath()
	b.moveTo(x, y)
}

// roundRect implements roundRect() after argument validation; radii are
// already expanded to the four corners [upperLeft, upperRight, lowerRight,
// lowerLeft] (non-negative, finite).
func (b builder) roundRect(x, y, w, h float64, cr [4]Radius) {
	if b.full(40) {
		return
	}
	ox, oy := x, y
	rev := (w < 0) != (h < 0)
	if w < 0 {
		x, w = x+w, -w
		cr[0], cr[1] = cr[1], cr[0]
		cr[3], cr[2] = cr[2], cr[3]
	}
	if h < 0 {
		y, h = y+h, -h
		cr[0], cr[3] = cr[3], cr[0]
		cr[1], cr[2] = cr[2], cr[1]
	}
	// Scale radii down so adjacent ones fit (spec step "scale").
	top := cr[0].X + cr[1].X
	right := cr[1].Y + cr[2].Y
	bottom := cr[2].X + cr[3].X
	left := cr[0].Y + cr[3].Y
	scale := 1.0
	for _, f := range [4]float64{w / top, h / right, w / bottom, h / left} {
		if f < scale { // NaN (0/0) never compares less
			scale = f
		}
	}
	if scale < 1 {
		for i := range cr {
			cr[i].X *= scale
			cr[i].Y *= scale
		}
	}
	tmp := &gfx.Path{}
	var radii gfx.CornerRadii
	for i := range cr {
		radii[i] = geom.Point{X: cr[i].X, Y: cr[i].Y}
	}
	tmp.RoundRect(x, y, w, h, radii)
	if rev {
		// Keep the winding of rect(): a mirrored rectangle runs the other way.
		r := tmp.Reversed()
		tmp = r
	}
	b.splice(tmp, false)
	b.moveTo(ox, oy)
}

// expandRadii applies the roundRect radii rules. ok=false means "return
// silently" (non-finite value); err is a RangeError.
func expandRadii(radii []Radius) (out [4]Radius, ok bool, err error) {
	if len(radii) == 0 {
		radii = []Radius{{0, 0}}
	}
	if len(radii) > 4 {
		return out, false, newErr(ErrRange, "radii must have 1 to 4 elements")
	}
	for _, r := range radii {
		if !allFinite(r.X, r.Y) {
			return out, false, nil
		}
	}
	for _, r := range radii {
		if r.X < 0 || r.Y < 0 {
			return out, false, newErr(ErrRange, "negative radius")
		}
	}
	switch len(radii) {
	case 4:
		out = [4]Radius{radii[0], radii[1], radii[2], radii[3]}
	case 3:
		out = [4]Radius{radii[0], radii[1], radii[2], radii[1]}
	case 2:
		out = [4]Radius{radii[0], radii[1], radii[0], radii[1]}
	case 1:
		out = [4]Radius{radii[0], radii[0], radii[0], radii[0]}
	}
	return out, true, nil
}

// ---- default path on the context ----

func (c *Context2D) b() builder { return builder{p: &c.path, m: c.st.ctm} }

// BeginPath empties the current default path.
func (c *Context2D) BeginPath() { c.path.Reset() }

// ClosePath closes the current subpath.
func (c *Context2D) ClosePath() { c.path.Close() }

// MoveTo starts a new subpath.
func (c *Context2D) MoveTo(x, y float64) {
	if invertible(c.st.ctm) {
		c.b().moveTo(x, y)
	}
}

// LineTo adds a straight line.
func (c *Context2D) LineTo(x, y float64) {
	if invertible(c.st.ctm) {
		c.b().lineTo(x, y)
	}
}

// QuadraticCurveTo adds a quadratic Bézier.
func (c *Context2D) QuadraticCurveTo(cpx, cpy, x, y float64) {
	if invertible(c.st.ctm) {
		c.b().quadTo(cpx, cpy, x, y)
	}
}

// BezierCurveTo adds a cubic Bézier.
func (c *Context2D) BezierCurveTo(cp1x, cp1y, cp2x, cp2y, x, y float64) {
	if invertible(c.st.ctm) {
		c.b().cubicTo(cp1x, cp1y, cp2x, cp2y, x, y)
	}
}

// ArcTo adds an arc tangent to the lines (current point)→(x1,y1)→(x2,y2).
// A negative radius raises IndexSizeError.
func (c *Context2D) ArcTo(x1, y1, x2, y2, radius float64) error {
	if !allFinite(x1, y1, x2, y2, radius) {
		return nil
	}
	if radius < 0 {
		return newErr(ErrIndexSize, "negative radius")
	}
	if invertible(c.st.ctm) {
		c.b().arcTo(x1, y1, x2, y2, radius)
	}
	return nil
}

// Arc adds a circular arc. A negative radius raises IndexSizeError.
func (c *Context2D) Arc(x, y, radius, startAngle, endAngle float64, counterclockwise bool) error {
	return c.Ellipse(x, y, radius, radius, 0, startAngle, endAngle, counterclockwise)
}

// Ellipse adds an elliptical arc. Negative radii raise IndexSizeError.
func (c *Context2D) Ellipse(x, y, rx, ry, rotation, startAngle, endAngle float64, counterclockwise bool) error {
	if !allFinite(x, y, rx, ry, rotation, startAngle, endAngle) {
		return nil
	}
	if rx < 0 || ry < 0 {
		return newErr(ErrIndexSize, "negative radius")
	}
	if invertible(c.st.ctm) {
		c.b().ellipse(x, y, rx, ry, rotation, startAngle, endAngle, counterclockwise)
	}
	return nil
}

// Rect adds a closed rectangle subpath.
func (c *Context2D) Rect(x, y, w, h float64) {
	if invertible(c.st.ctm) {
		c.b().rect(x, y, w, h)
	}
}

// RoundRect adds a rounded rectangle. radii follow the IDL: 1-4 values
// (else RangeError), negative values raise RangeError, non-finite values
// make the call a no-op. No radii means [0].
func (c *Context2D) RoundRect(x, y, w, h float64, radii ...Radius) error {
	if !allFinite(x, y, w, h) {
		return nil
	}
	cr, ok, err := expandRadii(radii)
	if err != nil || !ok {
		return err
	}
	if invertible(c.st.ctm) {
		c.b().roundRect(x, y, w, h, cr)
	}
	return nil
}

// ---- Path2D ----

// Path2D is a standalone path (WHATWG Path2D) in its own coordinate space.
type Path2D struct {
	p gfx.Path
}

// NewPath2D returns an empty path.
func NewPath2D() *Path2D { return &Path2D{} }

// ClonePath2D implements new Path2D(path).
func ClonePath2D(src *Path2D) *Path2D {
	if src == nil {
		return &Path2D{}
	}
	return &Path2D{p: *src.p.Clone()}
}

// ParsePath2D implements new Path2D(svgPathData). Per SVG error handling the
// path is built up to the first error.
func ParsePath2D(d string) *Path2D {
	p := &Path2D{}
	parseSVGPath(d, &p.p)
	return p
}

func (p *Path2D) b() builder { return builder{p: &p.p, m: geom.Identity} }

// GfxPath returns the underlying path (read-only).
func (p *Path2D) GfxPath() *gfx.Path { return &p.p }

// AddPath appends path transformed by m (DOMMatrix2DInit converted by the
// bindings; non-finite components make it a no-op). Per spec, a new
// subpath is then started at this path's previous last point.
func (p *Path2D) AddPath(path *Path2D, m geom.Matrix) {
	if path == nil || !allFinite(m.A, m.B, m.C, m.D, m.E, m.F) {
		return
	}
	if len(p.p.Points())+len(path.p.Points()) > maxPathPoints {
		return
	}
	last, hadLast := p.p.CurrentPoint()
	src := path.p.Clone() // path may be p itself
	b := builder{p: &p.p, m: m}
	b.splice(src, false)
	if hadLast {
		p.p.MoveTo(last.X, last.Y)
	}
}

func (p *Path2D) ClosePath()                            { p.b().closePath() }
func (p *Path2D) MoveTo(x, y float64)                   { p.b().moveTo(x, y) }
func (p *Path2D) LineTo(x, y float64)                   { p.b().lineTo(x, y) }
func (p *Path2D) QuadraticCurveTo(cx, cy, x, y float64) { p.b().quadTo(cx, cy, x, y) }
func (p *Path2D) BezierCurveTo(c1x, c1y, c2x, c2y, x, y float64) {
	p.b().cubicTo(c1x, c1y, c2x, c2y, x, y)
}
func (p *Path2D) Rect(x, y, w, h float64) { p.b().rect(x, y, w, h) }

// ArcTo: see Context2D.ArcTo.
func (p *Path2D) ArcTo(x1, y1, x2, y2, radius float64) error {
	if !allFinite(x1, y1, x2, y2, radius) {
		return nil
	}
	if radius < 0 {
		return newErr(ErrIndexSize, "negative radius")
	}
	p.b().arcTo(x1, y1, x2, y2, radius)
	return nil
}

// Arc: see Context2D.Arc.
func (p *Path2D) Arc(x, y, radius, startAngle, endAngle float64, ccw bool) error {
	return p.Ellipse(x, y, radius, radius, 0, startAngle, endAngle, ccw)
}

// Ellipse: see Context2D.Ellipse.
func (p *Path2D) Ellipse(x, y, rx, ry, rotation, startAngle, endAngle float64, ccw bool) error {
	if !allFinite(x, y, rx, ry, rotation, startAngle, endAngle) {
		return nil
	}
	if rx < 0 || ry < 0 {
		return newErr(ErrIndexSize, "negative radius")
	}
	p.b().ellipse(x, y, rx, ry, rotation, startAngle, endAngle, ccw)
	return nil
}

// RoundRect: see Context2D.RoundRect.
func (p *Path2D) RoundRect(x, y, w, h float64, radii ...Radius) error {
	if !allFinite(x, y, w, h) {
		return nil
	}
	cr, ok, err := expandRadii(radii)
	if err != nil || !ok {
		return err
	}
	p.b().roundRect(x, y, w, h, cr)
	return nil
}
