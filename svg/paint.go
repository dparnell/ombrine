package svg

import (
	"image"
	"image/color"
	"math"
	"strings"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/internal/geom"
)

func solid(c css.Color, opacity float64) gfx.Paint {
	a := float64(c.A) * clamp01(opacity)
	return gfx.Solid{R: c.R, G: c.G, B: c.B, A: uint8(a + 0.5)}
}

func clamp01(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// resolvePaint turns a computed fill/stroke into a gfx paint. ok is false
// when nothing should be painted.
func (r *renderer) resolvePaint(cx *ctx, n *dom.Node, p css.Paint, opacity float64, bbox func() geom.Rect, stroke bool) (gfx.Paint, bool) {
	if opacity <= 0 {
		return nil, false
	}
	switch p.Kind {
	case css.PaintNone:
		return nil, false
	case css.PaintColor:
		if p.Color.A == 0 {
			return nil, false
		}
		return solid(p.Color, opacity), true
	case css.PaintContextFill, css.PaintContextStroke:
		pc := cx.ctxPaint
		if pc == nil {
			return nil, false
		}
		src := pc.cs.Fill
		op := opacity
		if p.Kind == css.PaintContextStroke {
			src = pc.cs.Stroke
		}
		if src.Kind == css.PaintContextFill || src.Kind == css.PaintContextStroke {
			// Context of the context: resolve in the context element's ctx.
			if pc.cx == nil {
				return nil, false
			}
			return r.resolvePaint(pc.cx, pc.n, src, op, pc.bbox, stroke)
		}
		cc := cx
		if pc.cx != nil {
			cc = pc.cx
		}
		paint, ok := r.resolvePaint(cc, pc.n, src, op, pc.bbox, stroke)
		if !ok {
			return nil, false
		}
		// Paint servers are defined in the context element's user space.
		if pc.cx != nil && pc.cx.ctm != cx.ctm {
			if inv, ok2 := cx.ctm.Invert(); ok2 {
				paint = transformPaint(paint, inv.Mul(pc.cx.ctm))
			}
		}
		return paint, true
	case css.PaintURL:
		el := r.refElement(p.URL)
		var paint gfx.Paint
		ok := false
		if el != nil && isPaintServer(el) && r.obbEmpty(el, bbox) {
			// Bounding-box units on an element without width or height
			// (e.g. a horizontal line): the server is unusable, and
			// Firefox/Chrome then use the fallback color (W3C test
			// pservers-grad-17-b).
			return r.fallback(p, opacity)
		}
		if el != nil {
			switch el.LocalName {
			case "linearGradient", "radialGradient":
				paint, ok = r.gradientPaint(cx, el, bbox, opacity)
			case "pattern":
				paint, ok = r.patternPaint(cx, el, bbox, opacity)
			}
			if isPaintServer(el) {
				// A valid reference that cannot paint (no stops, empty
				// bbox, ...) paints nothing; the fallback is only for
				// invalid references.
				return paint, ok
			}
		}
		return r.fallback(p, opacity)
	}
	return nil, false
}

// obbEmpty reports whether paint server el uses objectBoundingBox units
// while the painted element's bounding box has zero width or height.
func (r *renderer) obbEmpty(el *dom.Node, bbox func() geom.Rect) bool {
	chain := r.hrefChain(el)
	var obb bool
	if el.LocalName == "pattern" {
		u, _ := r.chainAttr(chain, "patternUnits", "pattern")
		cu, _ := r.chainAttr(chain, "patternContentUnits", "pattern")
		obb = strings.TrimSpace(u) != "userSpaceOnUse" || strings.TrimSpace(cu) == "objectBoundingBox"
	} else {
		u, _ := r.chainAttr(chain, "gradientUnits", "linearGradient", "radialGradient")
		obb = strings.TrimSpace(u) != "userSpaceOnUse"
	}
	if !obb {
		return false
	}
	b := bbox()
	return !(b.W() > 0 && b.H() > 0)
}

func isPaintServer(el *dom.Node) bool {
	switch el.LocalName {
	case "linearGradient", "radialGradient", "pattern":
		return true
	}
	return false
}

func (r *renderer) fallback(p css.Paint, opacity float64) (gfx.Paint, bool) {
	if p.HasFallback && p.Color.A > 0 {
		return solid(p.Color, opacity), true
	}
	return nil, false
}

// transformPaint pre-multiplies a paint's transform by m (paint space is
// then interpreted in a different user space).
func transformPaint(p gfx.Paint, m geom.Matrix) gfx.Paint {
	switch g := p.(type) {
	case *gfx.LinearGradient:
		c := *g
		c.Transform = m.Mul(ident(c.Transform))
		return &c
	case *gfx.RadialGradient:
		c := *g
		c.Transform = m.Mul(ident(c.Transform))
		return &c
	case *gfx.Pattern:
		c := *g
		c.Transform = m.Mul(ident(c.Transform))
		return &c
	}
	return p
}

func ident(m geom.Matrix) geom.Matrix {
	if m == (geom.Matrix{}) {
		return geom.Identity
	}
	return m
}

// hrefChain returns el followed by the elements reached through href
// (same-document, cycle-safe, bounded).
func (r *renderer) hrefChain(el *dom.Node) []*dom.Node {
	chain := []*dom.Node{el}
	seen := map[*dom.Node]bool{el: true}
	for len(chain) < 16 {
		next := r.hrefElement(chain[len(chain)-1])
		if next == nil || seen[next] {
			break
		}
		seen[next] = true
		chain = append(chain, next)
	}
	return chain
}

// chainAttr finds the first attribute value in an href chain. If kinds is
// non-empty, only elements with those local names are consulted.
func (r *renderer) chainAttr(chain []*dom.Node, name string, kinds ...string) (string, bool) {
	for _, e := range chain {
		if len(kinds) > 0 {
			ok := false
			for _, k := range kinds {
				if e.LocalName == k {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		if v, ok := r.getAttr(e, name); ok {
			return v, true
		}
	}
	return "", false
}

type stop struct {
	offset float64
	c      color.NRGBA
}

// gradientStops collects the stops of the first gradient in the chain that
// has any.
func (r *renderer) gradientStops(chain []*dom.Node, opacity float64) []stop {
	for _, e := range chain {
		if e.LocalName != "linearGradient" && e.LocalName != "radialGradient" {
			continue
		}
		var stops []stop
		has := false
		last := 0.0
		for c := e.FirstChild; c != nil; c = c.NextSibling {
			if !isSVG(c, "stop") {
				continue
			}
			has = true
			off := 0.0
			if s, ok := r.getAttr(c, "offset"); ok {
				s = strings.TrimSpace(s)
				if strings.HasSuffix(s, "%") {
					if v, ok := parseNumber(s[:len(s)-1]); ok {
						off = v / 100
					}
				} else if v, ok := parseNumber(s); ok {
					off = v
				}
			}
			off = clamp01(off)
			if off < last {
				off = last
			}
			last = off
			cs := r.st.styleOf(c)
			col := cs.StopColor
			a := float64(col.A) * clamp01(cs.StopOpacity) * clamp01(opacity)
			stops = append(stops, stop{off, color.NRGBA{col.R, col.G, col.B, uint8(a + 0.5)}})
			if len(stops) > 4096 {
				break
			}
		}
		if has {
			return stops
		}
	}
	return nil
}

func (r *renderer) spreadOf(chain []*dom.Node) gfx.Spread {
	v, _ := r.chainAttr(chain, "spreadMethod", "linearGradient", "radialGradient")
	switch strings.TrimSpace(v) {
	case "reflect":
		return gfx.SpreadReflect
	case "repeat":
		return gfx.SpreadRepeat
	}
	return gfx.SpreadPad
}

// bboxMatrix maps the unit square onto b.
func bboxMatrix(b geom.Rect) geom.Matrix {
	return geom.Matrix{A: b.W(), D: b.H(), E: b.Min.X, F: b.Min.Y}
}

// gradientPaint builds a linear or radial gradient paint.
func (r *renderer) gradientPaint(cx *ctx, el *dom.Node, bbox func() geom.Rect, opacity float64) (gfx.Paint, bool) {
	chain := r.hrefChain(el)
	stops := r.gradientStops(chain, opacity)
	if len(stops) == 0 {
		return nil, false
	}
	if len(stops) == 1 {
		return stops[0].c, true
	}
	units, _ := r.chainAttr(chain, "gradientUnits", "linearGradient", "radialGradient")
	obb := strings.TrimSpace(units) != "userSpaceOnUse"
	cs := r.st.styleOf(el)
	lc := r.lenCtx(cx, cs)
	var unitM geom.Matrix = geom.Identity
	if obb {
		b := bbox()
		if b.W() <= 0 || b.H() <= 0 {
			return nil, false
		}
		unitM = bboxMatrix(b)
	}
	gt := geom.Identity
	if s, ok := r.chainAttr(chain, "gradientTransform", "linearGradient", "radialGradient"); ok {
		if m, ok := parseTransform(s); ok {
			gt = m
		}
	}
	m := unitM.Mul(gt)
	if !invertible(m) {
		// Degenerate transform: paint with the last stop color.
		return stops[len(stops)-1].c, true
	}
	get := func(name string, def Length, ax axis) float64 {
		l := def
		if s, ok := r.chainAttr(chain, name, el.LocalName); ok {
			if v, ok := parseLength(s); ok {
				l = v
			}
		}
		if obb {
			return l.fraction(lc)
		}
		return l.resolve(lc, ax)
	}
	var g *gfx.Gradient
	var paint gfx.Paint
	if el.LocalName == "linearGradient" {
		x1 := get("x1", Length{V: 0, U: uPct}, axisX)
		y1 := get("y1", Length{V: 0, U: uPct}, axisY)
		x2 := get("x2", Length{V: 100, U: uPct}, axisX)
		y2 := get("y2", Length{V: 0, U: uPct}, axisY)
		if x1 == x2 && y1 == y2 {
			return stops[len(stops)-1].c, true
		}
		lg := gfx.NewLinearGradient(x1, y1, x2, y2)
		g, paint = &lg.Gradient, lg
	} else {
		cxv := get("cx", Length{V: 50, U: uPct}, axisX)
		cyv := get("cy", Length{V: 50, U: uPct}, axisY)
		rv := get("r", Length{V: 50, U: uPct}, axisOther)
		fx, fy := cxv, cyv
		if _, ok := r.chainAttr(chain, "fx", "radialGradient"); ok {
			fx = get("fx", Length{}, axisX)
		}
		if _, ok := r.chainAttr(chain, "fy", "radialGradient"); ok {
			fy = get("fy", Length{}, axisY)
		}
		fr := get("fr", Length{V: 0, U: uPct}, axisOther)
		if rv <= 0 {
			return stops[len(stops)-1].c, true
		}
		if fr < 0 {
			fr = 0
		}
		if fr > rv {
			fr = rv
		}
		// SVG 2 focal semantics: when the focal circle lies outside the end
		// circle a cone is drawn (two-circle canvas model). SVG 1.1
		// clamping (ClampFocalSVG11) applies only when fr == 0 and the
		// focal point is outside, matching browsers' behavior for legacy
		// content.
		rg := gfx.NewRadialGradient(fx, fy, fr, cxv, cyv, rv)
		if fr == 0 && math.Hypot(fx-cxv, fy-cyv) > rv {
			rg.ClampFocalSVG11()
		}
		g, paint = &rg.Gradient, rg
	}
	for _, s := range stops {
		g.AddColorStop(s.offset, s.c)
	}
	g.Spread = r.spreadOf(chain)
	g.Transform = m
	g.InterpolateUnpremultiplied = true
	return paint, true
}

// patternPaint renders a pattern tile and returns an image pattern.
func (r *renderer) patternPaint(cx *ctx, el *dom.Node, bbox func() geom.Rect, opacity float64) (gfx.Paint, bool) {
	if !r.enter(el) {
		return nil, false
	}
	defer r.leave(el)
	chain := r.hrefChain(el)
	units, _ := r.chainAttr(chain, "patternUnits", "pattern")
	obb := strings.TrimSpace(units) != "userSpaceOnUse"
	cunits, _ := r.chainAttr(chain, "patternContentUnits", "pattern")
	cobb := strings.TrimSpace(cunits) == "objectBoundingBox"
	cs := r.st.styleOf(el)
	lc := r.lenCtx(cx, cs)
	get := func(name string, ax axis) float64 {
		l := Length{}
		if s, ok := r.chainAttr(chain, name, "pattern"); ok {
			if v, ok := parseLength(s); ok {
				l = v
			}
		}
		if obb {
			return l.fraction(lc)
		}
		return l.resolve(lc, ax)
	}
	x, y, w, h := get("x", axisX), get("y", axisY), get("width", axisX), get("height", axisY)
	var b geom.Rect
	if obb || cobb {
		b = bbox()
		if b.W() <= 0 || b.H() <= 0 {
			return nil, false
		}
	}
	if obb {
		x, y, w, h = b.Min.X+x*b.W(), b.Min.Y+y*b.H(), w*b.W(), h*b.H()
	}
	if !(w > 0 && h > 0) {
		return nil, false
	}
	pt := geom.Identity
	if s, ok := r.chainAttr(chain, "patternTransform", "pattern"); ok {
		if m, ok := parseTransform(s); ok {
			pt = m
		}
	}
	if !invertible(pt) {
		return nil, false
	}
	// Content element: first in chain with element children.
	var content *dom.Node
	for _, e := range chain {
		if e.LocalName == "pattern" && e.FirstElementChild() != nil {
			content = e
			break
		}
	}
	if content == nil {
		return nil, false
	}
	// Content transform in tile space (origin at the tile's top-left).
	var ct geom.Matrix
	vbs, hasVB := r.chainAttr(chain, "viewBox", "pattern")
	vb, vbState := parseViewBox(vbs)
	if hasVB && vbState == vbDisabled {
		return nil, false
	}
	if vbState == vbValid {
		par, _ := r.chainAttr(chain, "preserveAspectRatio", "pattern")
		ct = ViewBoxTransform(vb, ParseAspect(par), geom.RectXYWH(0, 0, w, h))
	} else if cobb {
		// Pattern content coordinates have their origin at the tile's
		// top-left corner (as in Firefox/Chrome/resvg).
		ct = geom.Scale(b.W(), b.H())
	} else {
		ct = geom.Identity
	}
	// Tile resolution from the device scale of user space.
	full := cx.ctm.Mul(pt)
	sx := math.Hypot(full.A, full.B)
	sy := math.Hypot(full.C, full.D)
	if !(sx > 0) || !(sy > 0) {
		return nil, false
	}
	pw := int(math.Ceil(w * sx))
	ph := int(math.Ceil(h * sy))
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	// Cap the tile size; lower the resolution if needed.
	for pw > MaxPatternTile || ph > MaxPatternTile || pw*ph > MaxBufferPixels/4 {
		pw = (pw + 1) / 2
		ph = (ph + 1) / 2
	}
	rc := image.Rect(0, 0, pw, ph)
	if !r.chargePixels(rc) {
		return nil, false
	}
	tile := image.NewRGBA(rc)
	tc := gfx.NewCanvas(tile)
	scale := geom.Scale(float64(pw)/w, float64(ph)/h)
	sub := &ctx{c: tc, ctm: scale.Mul(ct), vpW: cx.vpW, vpH: cx.vpH, depth: cx.depth + 1, useDepth: cx.useDepth}
	if vbState == vbValid {
		sub.vpW, sub.vpH = vb.W(), vb.H()
	}
	pcs := r.st.styleOf(content)
	r.renderChildren(sub, content, pcs)
	if opacity < 1 {
		scaleAlpha(tile, opacity)
	}
	pat := gfx.NewPattern(tile, gfx.Repeat)
	pat.Transform = pt.Mul(geom.Translate(x, y)).Mul(geom.Scale(w/float64(pw), h/float64(ph)))
	return pat, true
}

// scaleAlpha multiplies a premultiplied image by a.
func scaleAlpha(img *image.RGBA, a float64) {
	k := uint32(clamp01(a)*256 + 0.5)
	for i := range img.Pix {
		img.Pix[i] = uint8((uint32(img.Pix[i]) * k) >> 8)
	}
}
