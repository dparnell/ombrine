package svg

import (
	"math"
	"strings"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/internal/geom"
)

// shapeGeometry returns the path of a basic shape or <path> in user units,
// with marker segments (nil when the shape renders nothing).
func (r *renderer) shapeGeometry(cx *ctx, n *dom.Node, cs *css.ComputedStyle) *pathData {
	lc := r.lenCtx(cx, cs)
	switch n.LocalName {
	case "path":
		if cs.D != "" {
			return parsePathData(cssPathString(cs.D))
		}
		if pd, ok := r.pathCache[n]; ok {
			return pd
		}
		d, _ := r.getAttr(n, "d")
		pd := parsePathData(d)
		if len(r.pathCache) < 1<<16 {
			r.pathCache[n] = pd
		}
		return pd
	case "rect":
		x := resolveCSS(cs.X, lc, axisX)
		y := resolveCSS(cs.Y, lc, axisY)
		w := resolveCSS(cs.Width, lc, axisX)
		h := resolveCSS(cs.Height, lc, axisY)
		if cs.Width.IsAuto() || cs.Height.IsAuto() || w <= 0 || h <= 0 {
			return nil
		}
		rx, ry := 0.0, 0.0
		rxAuto, ryAuto := cs.Rx.IsAuto(), cs.Ry.IsAuto()
		if !rxAuto {
			rx = resolveCSS(cs.Rx, lc, axisX)
		}
		if !ryAuto {
			ry = resolveCSS(cs.Ry, lc, axisY)
		}
		if rx < 0 {
			rx, rxAuto = 0, true
		}
		if ry < 0 {
			ry, ryAuto = 0, true
		}
		switch {
		case rxAuto && ryAuto:
			rx, ry = 0, 0
		case rxAuto:
			rx = ry
		case ryAuto:
			ry = rx
		}
		rx = math.Min(rx, w/2)
		ry = math.Min(ry, h/2)
		p := gfx.NewPath()
		if rx > 0 && ry > 0 {
			// SVG order: start at (x+rx, y), clockwise.
			p.MoveTo(x+rx, y)
			p.LineTo(x+w-rx, y)
			p.ArcToSVG(rx, ry, 0, false, true, x+w, y+ry)
			p.LineTo(x+w, y+h-ry)
			p.ArcToSVG(rx, ry, 0, false, true, x+w-rx, y+h)
			p.LineTo(x+rx, y+h)
			p.ArcToSVG(rx, ry, 0, false, true, x, y+h-ry)
			p.LineTo(x, y+ry)
			p.ArcToSVG(rx, ry, 0, false, true, x+rx, y)
			p.Close()
		} else {
			p.MoveTo(x, y)
			p.LineTo(x+w, y)
			p.LineTo(x+w, y+h)
			p.LineTo(x, y+h)
			p.Close()
		}
		return &pathData{path: p, errAt: -1}
	case "circle":
		cxv := resolveCSS(cs.Cx, lc, axisX)
		cyv := resolveCSS(cs.Cy, lc, axisY)
		rv := resolveCSS(cs.R, lc, axisOther)
		if rv <= 0 {
			return nil
		}
		p := gfx.NewPath()
		p.EllipseShape(cxv, cyv, rv, rv)
		return &pathData{path: p, errAt: -1}
	case "ellipse":
		cxv := resolveCSS(cs.Cx, lc, axisX)
		cyv := resolveCSS(cs.Cy, lc, axisY)
		rx, ry := -1.0, -1.0
		if !cs.Rx.IsAuto() {
			rx = resolveCSS(cs.Rx, lc, axisX)
		}
		if !cs.Ry.IsAuto() {
			ry = resolveCSS(cs.Ry, lc, axisY)
		}
		if cs.Rx.IsAuto() {
			rx = ry
		}
		if cs.Ry.IsAuto() {
			ry = rx
		}
		if rx <= 0 || ry <= 0 {
			return nil
		}
		p := gfx.NewPath()
		p.EllipseShape(cxv, cyv, rx, ry)
		return &pathData{path: p, errAt: -1}
	case "line":
		x1 := attrLength(r.av(n), "x1", Length{}).resolve(lc, axisX)
		y1 := attrLength(r.av(n), "y1", Length{}).resolve(lc, axisY)
		x2 := attrLength(r.av(n), "x2", Length{}).resolve(lc, axisX)
		y2 := attrLength(r.av(n), "y2", Length{}).resolve(lc, axisY)
		p := gfx.NewPath()
		p.MoveTo(x1, y1)
		p.LineTo(x2, y2)
		a, b := geom.Pt(x1, y1), geom.Pt(x2, y2)
		return &pathData{path: p, errAt: -1, segs: []pathSeg{
			{kind: segMove, p0: a, p1: a},
			{kind: segLine, p0: a, p1: b, t0: b.Sub(a), t1: b.Sub(a)},
		}}
	case "polyline", "polygon":
		s, _ := r.getAttr(n, "points")
		nums, _ := parseNumberList(s)
		if len(nums)%2 == 1 {
			nums = nums[:len(nums)-1] // odd count: render up to the error
		}
		if len(nums) < 4 {
			return nil
		}
		pd := &pathData{path: gfx.NewPath(), errAt: -1}
		var prev, first geom.Point
		for i := 0; i+1 < len(nums); i += 2 {
			pt := geom.Pt(nums[i], nums[i+1])
			if i == 0 {
				pd.path.MoveTo(pt.X, pt.Y)
				pd.segs = append(pd.segs, pathSeg{kind: segMove, p0: pt, p1: pt})
				first = pt
			} else {
				pd.path.LineTo(pt.X, pt.Y)
				pd.segs = append(pd.segs, pathSeg{kind: segLine, p0: prev, p1: pt, t0: pt.Sub(prev), t1: pt.Sub(prev)})
			}
			prev = pt
		}
		if n.LocalName == "polygon" {
			pd.path.Close()
			pd.segs = append(pd.segs, pathSeg{kind: segClose, p0: prev, p1: first, t0: first.Sub(prev), t1: first.Sub(prev)})
		}
		return pd
	}
	return nil
}

// cssPathString extracts path data from a computed `d` value ("path('...')"
// or raw data).
func cssPathString(d string) string {
	s := strings.TrimSpace(d)
	if strings.HasPrefix(s, "path(") && strings.HasSuffix(s, ")") {
		s = strings.TrimSpace(s[5 : len(s)-1])
		if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
			s = s[1 : len(s)-1]
		}
	}
	return s
}

func fillRule(r css.FillRule) gfx.FillRule {
	if r == css.FillRuleEvenodd {
		return gfx.EvenOdd
	}
	return gfx.NonZero
}

// paintOrder returns the order of fill (0), stroke (1), markers (2).
func paintOrder(s string) [3]int {
	def := [3]int{0, 1, 2}
	f := strings.Fields(s)
	if len(f) == 0 || f[0] == "normal" {
		return def
	}
	var out [3]int
	used := [3]bool{}
	k := 0
	for _, w := range f {
		v := -1
		switch w {
		case "fill":
			v = 0
		case "stroke":
			v = 1
		case "markers":
			v = 2
		}
		if v < 0 || used[v] || k >= 3 {
			return def
		}
		used[v] = true
		out[k] = v
		k++
	}
	for v := 0; v < 3; v++ {
		if !used[v] {
			out[k] = v
			k++
		}
	}
	return out
}

// strokeStyle builds the gfx stroke style for an element; ok is false when
// nothing should be stroked.
func (r *renderer) strokeStyle(cx *ctx, n *dom.Node, cs *css.ComputedStyle, pathLen func() float64) (gfx.StrokeStyle, bool) {
	lc := r.lenCtx(cx, cs)
	w := resolveCSS(cs.StrokeWidth, lc, axisOther)
	if !(w > 0) {
		return gfx.StrokeStyle{}, false
	}
	s := gfx.StrokeStyle{Width: w, MiterLimit: cs.StrokeMiterlimit}
	if s.MiterLimit < 1 {
		s.MiterLimit = 4
	}
	switch cs.StrokeLinecap {
	case css.StrokeLinecapRound:
		s.Cap = gfx.RoundCap
	case css.StrokeLinecapSquare:
		s.Cap = gfx.SquareCap
	}
	switch cs.StrokeLinejoin {
	case css.StrokeLinejoinRound:
		s.Join = gfx.RoundJoin
	case css.StrokeLinejoinBevel:
		s.Join = gfx.BevelJoin
	case css.StrokeLinejoinMiterClip:
		s.Join = gfx.MiterClipJoin
	case css.StrokeLinejoinArcs:
		// Between straight segments arcs equals miter-clip; joins with
		// curves are handled by strokeArcs.
		s.Join = gfx.MiterClipJoin
	}
	if len(cs.StrokeDasharray) > 0 {
		dash := make([]float64, 0, len(cs.StrokeDasharray))
		sum := 0.0
		valid := true
		for _, l := range cs.StrokeDasharray {
			v := resolveCSS(l, lc, axisOther)
			if v < 0 || !finite(v) {
				valid = false
				break
			}
			sum += v
			dash = append(dash, v)
		}
		if valid && sum > 0 {
			off := resolveCSS(cs.StrokeDashoffset, lc, axisOther)
			// pathLength scales dash lengths (SVG 2 §9.4.3).
			if pl, ok := r.getAttr(n, "pathLength"); ok && pathLen != nil {
				if v, ok := parseNumber(pl); ok && v > 0 {
					scale := pathLen() / v
					for i := range dash {
						dash[i] *= scale
					}
					off *= scale
				}
			}
			// Guard against pathological dash counts.
			if pathLen != nil && len(dash) > 0 {
				total := 0.0
				for _, d := range dash {
					total += d
				}
				if pl := pathLen(); total > 0 && pl/total*float64(len(dash)) > 1e6 {
					dash = nil
				}
			}
			s.Dash = dash
			s.DashOffset = off
		}
	}
	if cs.VectorEffect == css.VectorEffectNonScalingStroke {
		s.NonScaling = true
		s.Width *= r.hostScale
		for i := range s.Dash {
			s.Dash[i] *= r.hostScale
		}
		s.DashOffset *= r.hostScale
	}
	return s, true
}

// renderShape renders a basic shape or path.
func (r *renderer) renderShape(cx *ctx, n *dom.Node, cs *css.ComputedStyle) {
	pd := r.shapeGeometry(cx, n, cs)
	if pd == nil || pd.path == nil {
		return
	}
	hasMarkers := (n.LocalName == "path" || n.LocalName == "line" || n.LocalName == "polyline" || n.LocalName == "polygon") &&
		(cs.MarkerStart != "" || cs.MarkerMid != "" || cs.MarkerEnd != "")
	if pd.path.Empty() && !hasMarkers {
		return
	}
	lc := r.lenCtx(cx, cs)
	var bbCache *geom.Rect
	bbox := func() geom.Rect {
		if bbCache == nil {
			b := pd.path.Bounds()
			bbCache = &b
		}
		return *bbCache
	}
	local := r.localTransform(n, cs, lc, bbox)
	r.paintElement(cx, n, cs, local, bbox, func(cc *ctx) {
		if cs.Visibility != css.VisibilityVisible {
			return
		}
		r.paintPath(cc, n, cs, pd, bbox, hasMarkers)
	})
}

// paintPath fills, strokes and adds markers to a path in paint order.
func (r *renderer) paintPath(cx *ctx, n *dom.Node, cs *css.ComputedStyle, pd *pathData, bbox func() geom.Rect, hasMarkers bool) {
	c := cx.c
	var plen *float64
	pathLen := func() float64 {
		if plen == nil {
			v := pd.path.Length(0)
			plen = &v
		}
		return *plen
	}
	for _, step := range paintOrder(cs.PaintOrder) {
		switch step {
		case 0:
			if pd.path.Empty() {
				continue
			}
			if paint, ok := r.resolvePaint(cx, n, cs.Fill, cs.FillOpacity, bbox, false); ok {
				c.SetTransform(cx.ctm)
				c.Fill(pd.path, fillRule(cs.FillRule), paint)
			}
		case 1:
			if pd.path.Empty() {
				continue
			}
			st, ok := r.strokeStyle(cx, n, cs, pathLen)
			if !ok {
				continue
			}
			if paint, ok := r.resolvePaint(cx, n, cs.Stroke, cs.StrokeOpacity, bbox, true); ok {
				if cs.StrokeLinejoin == css.StrokeLinejoinArcs && len(st.Dash) == 0 && !st.NonScaling && hasCurvedJoin(pd.segs) {
					if r.strokeArcs(cx, pd, st, paint) {
						continue
					}
				}
				c.SetTransform(cx.ctm)
				c.Stroke(pd.path, st, paint)
			}
		case 2:
			if hasMarkers {
				r.renderMarkers(cx, n, cs, pd, bbox)
			}
		}
	}
}
