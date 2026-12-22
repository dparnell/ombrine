package gfx

import (
	"math"

	"browser/internal/geom"
)

const twoPi = 2 * math.Pi

// arcSegments appends cubic Béziers approximating an elliptical arc centered
// at (cx, cy) with radii rx, ry, x-axis rotation rot (radians), starting at
// parametric angle a0 and sweeping by sweep radians (positive = increasing
// angle, i.e. clockwise on a y-down screen). The start point is connected
// with LineTo (or MoveTo when the path has no current point).
func (p *Path) arcSegments(cx, cy, rx, ry, rot, a0, sweep float64, connect bool) {
	if !finite(cx) || !finite(cy) || !finite(rx) || !finite(ry) || !finite(rot) || !finite(a0) || !finite(sweep) {
		return
	}
	sinR, cosR := math.Sincos(rot)
	pt := func(ux, uy float64) (float64, float64) {
		x, y := ux*rx, uy*ry
		return cx + x*cosR - y*sinR, cy + x*sinR + y*cosR
	}
	s0, c0 := math.Sincos(a0)
	sx, sy := pt(c0, s0)
	if connect && p.hasCur {
		cp, _ := p.CurrentPoint()
		if math.Abs(cp.X-sx) > 1e-9*(1+math.Abs(sx)) || math.Abs(cp.Y-sy) > 1e-9*(1+math.Abs(sy)) {
			p.LineTo(sx, sy)
		} else {
			p.ensureStart()
		}
	} else {
		p.MoveTo(sx, sy)
	}
	if sweep == 0 {
		return
	}
	n := int(math.Ceil(math.Abs(sweep)/(math.Pi/2) - 1e-9))
	if n < 1 {
		n = 1
	}
	if n > 8 {
		n = 8
	}
	step := sweep / float64(n)
	k := 4.0 / 3.0 * math.Tan(step/4)
	a := a0
	for i := 0; i < n; i++ {
		sa, ca := math.Sincos(a)
		b := a + step
		if i == n-1 {
			b = a0 + sweep
		}
		sb, cb := math.Sincos(b)
		x1, y1 := pt(ca-k*sa, sa+k*ca)
		x2, y2 := pt(cb+k*sb, sb-k*cb)
		x3, y3 := pt(cb, sb)
		p.CubicTo(x1, y1, x2, y2, x3, y3)
		a = b
	}
}

// canvasSweep computes the swept angle for canvas arc()/ellipse() following
// the HTML spec (and Chromium's normalization).
func canvasSweep(a0, a1 float64, ccw bool) float64 {
	if !ccw && a1-a0 >= twoPi {
		return twoPi
	}
	if ccw && a0-a1 >= twoPi {
		return -twoPi
	}
	if !ccw {
		if a1 >= a0 {
			return a1 - a0
		}
		d := math.Mod(a0-a1, twoPi)
		if d == 0 {
			return 0
		}
		return twoPi - d
	}
	if a1 <= a0 {
		return a1 - a0
	}
	d := math.Mod(a1-a0, twoPi)
	if d == 0 {
		return 0
	}
	return -(twoPi - d)
}

// Arc adds a circular arc (canvas arc()): center (cx, cy), radius r, from
// angle a0 to a1 (radians), clockwise unless ccw. A line connects the current
// point to the arc start. Negative radius is ignored (canvas throws).
func (p *Path) Arc(cx, cy, r, a0, a1 float64, ccw bool) {
	p.Ellipse(cx, cy, r, r, 0, a0, a1, ccw)
}

// Ellipse adds an elliptical arc (canvas ellipse()).
func (p *Path) Ellipse(cx, cy, rx, ry, rotation, a0, a1 float64, ccw bool) {
	if rx < 0 || ry < 0 || !finite(a0) || !finite(a1) {
		return
	}
	p.arcSegments(cx, cy, rx, ry, rotation, a0, canvasSweep(a0, a1, ccw), true)
}

// ArcTo implements canvas arcTo(x1, y1, x2, y2, r): a line toward (x1,y1)
// joined by an arc of radius r tangent to both lines (x0,y0)-(x1,y1) and
// (x1,y1)-(x2,y2). Negative radius is ignored.
func (p *Path) ArcTo(x1, y1, x2, y2, r float64) {
	if !finite(x1) || !finite(y1) || !finite(x2) || !finite(y2) || !finite(r) || r < 0 {
		return
	}
	if !p.hasCur {
		p.MoveTo(x1, y1)
	}
	p0, _ := p.CurrentPoint()
	p1 := geom.Point{X: x1, Y: y1}
	p2 := geom.Point{X: x2, Y: y2}
	if p0.Eq(p1) || p1.Eq(p2) || r == 0 {
		p.LineTo(x1, y1)
		return
	}
	v1 := p0.Sub(p1)
	v2 := p2.Sub(p1)
	l1, l2 := v1.Len(), v2.Len()
	cross := v1.Cross(v2)
	if math.Abs(cross) <= 1e-12*l1*l2 {
		p.LineTo(x1, y1)
		return
	}
	cosT := v1.Dot(v2) / (l1 * l2)
	cosT = math.Max(-1, math.Min(1, cosT))
	theta := math.Acos(cosT) // angle at p1 between the two lines
	d := r / math.Tan(theta/2)
	u1 := v1.Mul(1 / l1)
	u2 := v2.Mul(1 / l2)
	t1 := p1.Add(u1.Mul(d))
	t2 := p1.Add(u2.Mul(d))
	bis := u1.Add(u2)
	bl := bis.Len()
	if bl == 0 || !finite(d) {
		p.LineTo(x1, y1)
		return
	}
	c := p1.Add(bis.Mul(r / math.Sin(theta/2) / bl))
	a0 := math.Atan2(t1.Y-c.Y, t1.X-c.X)
	a1 := math.Atan2(t2.Y-c.Y, t2.X-c.X)
	sweep := a1 - a0
	for sweep > math.Pi {
		sweep -= twoPi
	}
	for sweep < -math.Pi {
		sweep += twoPi
	}
	p.LineTo(t1.X, t1.Y)
	p.arcSegments(c.X, c.Y, r, r, 0, a0, sweep, true)
}

// ArcToSVG adds an SVG elliptical arc ("A" command) from the current point
// to (x, y) using endpoint parameterization (SVG 1.1 F.6.5/F.6.6): radii
// rx, ry, x-axis rotation xrot in DEGREES, and the large-arc and sweep flags.
// Out-of-range radii are corrected per spec; zero radii produce a line.
func (p *Path) ArcToSVG(rx, ry, xrot float64, largeArc, sweep bool, x, y float64) {
	if !finite(x) || !finite(y) || !finite(rx) || !finite(ry) || !finite(xrot) {
		return
	}
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	p0, _ := p.CurrentPoint()
	if p0.X == x && p0.Y == y {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		p.LineTo(x, y)
		return
	}
	phi := xrot * math.Pi / 180
	sinP, cosP := math.Sincos(phi)
	dx2, dy2 := (p0.X-x)/2, (p0.Y-y)/2
	x1p := cosP*dx2 + sinP*dy2
	y1p := -sinP*dx2 + cosP*dy2
	lambda := (x1p*x1p)/(rx*rx) + (y1p*y1p)/(ry*ry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	coef := 0.0
	if den != 0 && num > 0 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx
	cx := cosP*cxp - sinP*cyp + (p0.X+x)/2
	cy := sinP*cxp + cosP*cyp + (p0.Y+y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	ux, uy := (x1p-cxp)/rx, (y1p-cyp)/ry
	vx, vy := (-x1p-cxp)/rx, (-y1p-cyp)/ry
	theta1 := math.Atan2(uy, ux)
	dtheta := ang(ux, uy, vx, vy)
	if !sweep && dtheta > 0 {
		dtheta -= twoPi
	} else if sweep && dtheta < 0 {
		dtheta += twoPi
	}
	// Emit segments; replace the final point exactly with (x, y) to avoid
	// accumulated error.
	n := len(p.pts)
	p.arcSegments(cx, cy, rx, ry, phi, theta1, dtheta, true)
	if len(p.pts) > n {
		p.pts[len(p.pts)-1] = geom.Point{X: x, Y: y}
		p.cur = geom.Point{X: x, Y: y}
	}
}
