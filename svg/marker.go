package svg

import (
	"math"
	"strings"

	"browser/css"
	"browser/dom"
	"browser/internal/geom"
)

// markerVertex is a vertex where a marker is placed.
type markerVertex struct {
	pt    geom.Point
	in    geom.Point // incoming direction (zero if none)
	out   geom.Point // outgoing direction (zero if none)
	which int        // 0 start, 1 mid, 2 end
}

// markerVertices computes the marker positions and directions of a path
// (SVG 2 §11.6.3 "path vertices" and §11.6.2 orientation rules).
func markerVertices(segs []pathSeg) []markerVertex {
	if len(segs) == 0 {
		return nil
	}
	var vs []markerVertex
	// Index of the segment that started the current subpath, and the
	// vertex index of its moveto.
	subStartSeg := -1
	subStartV := -1
	for i, s := range segs {
		switch s.kind {
		case segMove:
			vs = append(vs, markerVertex{pt: s.p0})
			subStartSeg, subStartV = i, len(vs)-1
			// Outgoing direction: first drawing segment of the subpath.
			if i+1 < len(segs) && segs[i+1].kind != segMove {
				vs[len(vs)-1].out = segs[i+1].t0
			}
		default:
			v := markerVertex{pt: s.p1, in: s.t1}
			if i+1 < len(segs) && segs[i+1].kind != segMove {
				v.out = segs[i+1].t0
			}
			if s.kind == segClose && subStartSeg >= 0 {
				// The closing vertex continues into the subpath's first
				// segment, and the subpath start gets the closing segment
				// as incoming direction.
				nextIsMove := i+1 >= len(segs) || segs[i+1].kind == segMove
				if nextIsMove && subStartSeg+1 < len(segs) && segs[subStartSeg+1].kind != segMove && segs[subStartSeg+1].kind != segClose {
					v.out = segs[subStartSeg+1].t0
				}
				if subStartV >= 0 {
					vs[subStartV].in = s.t1
				}
			}
			vs = append(vs, v)
		}
	}
	for i := range vs {
		vs[i].which = 1
	}
	vs[0].which = 0
	vs[len(vs)-1].which = 2
	if len(vs) == 1 {
		vs[0].which = 0
	}
	return vs
}

// bisectAngle returns the marker orientation (radians) at a vertex.
func bisectAngle(in, out geom.Point) float64 {
	zi, zo := isZeroVec(in), isZeroVec(out)
	switch {
	case zi && zo:
		return 0
	case zi:
		return math.Atan2(out.Y, out.X)
	case zo:
		return math.Atan2(in.Y, in.X)
	}
	a1 := math.Atan2(in.Y, in.X)
	a2 := math.Atan2(out.Y, out.X)
	d := a2 - a1
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d <= -math.Pi {
		d += 2 * math.Pi
	}
	return a1 + d/2
}

// parseAngle parses an <angle> (deg default; deg, rad, grad, turn).
func parseAngle(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	p := scanner{s: s}
	v, ok := p.number()
	if !ok {
		return 0, false
	}
	switch strings.ToLower(s[p.i:]) {
	case "", "deg":
		return v, true
	case "rad":
		return v * 180 / math.Pi, true
	case "grad":
		return v * 0.9, true
	case "turn":
		return v * 360, true
	}
	return 0, false
}

// renderMarkers draws marker-start/mid/end for a path.
func (r *renderer) renderMarkers(cx *ctx, n *dom.Node, cs *css.ComputedStyle, pd *pathData, bbox func() geom.Rect) {
	vs := markerVertices(pd.segs)
	if len(vs) == 0 {
		return
	}
	sw := r.strokeWidth(cx, cs)
	pc := &paintCtx{n: n, cs: cs, bbox: bbox, cx: cx}
	refs := [3]string{cs.MarkerStart, cs.MarkerMid, cs.MarkerEnd}
	var els [3]*dom.Node
	for i, u := range refs {
		if u != "" {
			if el := r.refElement(u); isSVG(el, "marker") {
				els[i] = el
			}
		}
	}
	for i, v := range vs {
		el := els[v.which]
		if v.which == 1 && (i == 0 || i == len(vs)-1) {
			el = nil
		}
		if el == nil {
			continue
		}
		r.drawMarker(cx, el, v, sw, pc)
		// A single-vertex path gets both start and end markers.
		if len(vs) == 1 && els[2] != nil {
			v2 := v
			v2.which = 2
			r.drawMarker(cx, els[2], v2, sw, pc)
		}
		if r.work <= 0 {
			return
		}
	}
}

func (r *renderer) drawMarker(cx *ctx, el *dom.Node, v markerVertex, strokeWidth float64, pc *paintCtx) {
	if !r.enter(el) || !r.charge(1) {
		return
	}
	defer r.leave(el)
	mcs := r.st.styleOf(el)
	lc := r.lenCtx(cx, mcs)
	mw := attrLength(r.av(el), "markerWidth", Length{V: 3}).resolve(lc, axisX)
	mh := attrLength(r.av(el), "markerHeight", Length{V: 3}).resolve(lc, axisY)
	if !(mw > 0 && mh > 0) {
		return
	}
	vbs, _ := r.getAttr(el, "viewBox")
	vb, vbState := parseViewBox(vbs)
	if vbState == vbDisabled {
		return
	}
	vbM := geom.Identity
	vpW, vpH := mw, mh
	if vbState == vbValid {
		par, _ := r.getAttr(el, "preserveAspectRatio")
		vbM = ViewBoxTransform(vb, ParseAspect(par), geom.RectXYWH(0, 0, mw, mh))
		vpW, vpH = vb.W(), vb.H()
	}
	// refX/refY in viewBox coordinates (SVG 2 also allows keywords).
	refLC := &lenCtx{vpW: vpW, vpH: vpH, fontSize: lc.fontSize, rootFontSize: lc.rootFontSize, screenW: lc.screenW, screenH: lc.screenH}
	refX := markerRef(r.av(el), "refX", refLC, axisX, vb, vbState == vbValid, mw)
	refY := markerRef(r.av(el), "refY", refLC, axisY, vb, vbState == vbValid, mh)
	ref := vbM.Apply(geom.Pt(refX, refY))

	angle := 0.0
	orient, _ := r.getAttr(el, "orient")
	switch o := strings.TrimSpace(orient); o {
	case "auto":
		angle = bisectAngle(v.in, v.out)
	case "auto-start-reverse":
		angle = bisectAngle(v.in, v.out)
		if v.which == 0 {
			angle += math.Pi
		}
	default:
		if a, ok := parseAngle(o); ok {
			angle = a * math.Pi / 180
		}
	}
	scale := 1.0
	if u, _ := r.getAttr(el, "markerUnits"); strings.TrimSpace(u) != "userSpaceOnUse" {
		scale = strokeWidth
	}
	if !(scale > 0) {
		return
	}
	m := geom.Translate(v.pt.X, v.pt.Y).Mul(geom.Rotate(angle)).Mul(geom.Scale(scale, scale)).Mul(geom.Translate(-ref.X, -ref.Y))
	sub := *cx
	sub.ctm = cx.ctm.Mul(m)
	if !invertible(sub.ctm) {
		return
	}
	sub.vpW, sub.vpH = vpW, vpH
	sub.ctxPaint = pc
	sub.useHost = nil
	c := cx.c
	c.Save()
	defer c.Restore()
	if mcs.OverflowX != css.OverflowVisible && mcs.OverflowX != css.OverflowAuto {
		c.SetTransform(sub.ctm)
		c.ClipRect(geom.RectXYWH(0, 0, mw, mh))
	}
	sub.ctm = sub.ctm.Mul(vbM)
	// The marker's own transform attribute is ignored (SVG 1.1); children
	// inherit from the marker element.
	r.renderChildren(&sub, el, mcs)
}

func markerRef(el attrGetter, name string, lc *lenCtx, ax axis, vb geom.Rect, hasVB bool, size float64) float64 {
	s, ok := el.GetAttribute(name)
	if !ok {
		return 0
	}
	s = strings.TrimSpace(s)
	origin, extent := 0.0, size
	if hasVB {
		if ax == axisX {
			origin, extent = vb.Min.X, vb.W()
		} else {
			origin, extent = vb.Min.Y, vb.H()
		}
	}
	switch s {
	case "left", "top":
		return origin
	case "center":
		return origin + extent/2
	case "right", "bottom":
		return origin + extent
	}
	if l, ok := parseLength(s); ok {
		return l.resolve(lc, ax)
	}
	return 0
}
