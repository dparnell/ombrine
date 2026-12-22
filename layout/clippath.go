package layout

import (
	"image"
	"math"
	"strings"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/internal/geom"
	"browser/layout/fc"
)

// CSS Masking: clip-path.
//
// Basic shapes and geometry boxes become path clip nodes in the clip tree
// (so they clip painting of the element and its descendants and also hit
// testing). clip-path: url(#id) referencing an SVG <clipPath> is applied at
// paint time as a coverage mask of the element's effect group.

// refBoxRect returns the reference box area of b in absolute layout
// coordinates with its corner radii. SVG-only boxes map to the border box.
func refBoxRect(b *Box, area css.BoxArea, hasBox bool) (geom.Rect, gfx.CornerRadii) {
	cs := b.Style
	g := makeGeom(cs, borderRect(b), b.border, b.padding)
	if !hasBox {
		return g.border, g.rBorder
	}
	switch area {
	case css.BoxAreaMarginBox:
		m := b.margin
		r := geom.Rect{Min: geom.Pt(g.border.Min.X-m.Left, g.border.Min.Y-m.Top), Max: geom.Pt(g.border.Max.X+m.Right, g.border.Max.Y+m.Bottom)}
		rr := g.rBorder
		if !rr.IsZero() {
			grow := func(p geom.Point, dx, dy float64) geom.Point {
				if p.X <= 0 || p.Y <= 0 {
					return p
				}
				return geom.Pt(p.X+math.Max(0, dx), p.Y+math.Max(0, dy))
			}
			rr = gfx.CornerRadii{grow(rr[0], m.Left, m.Top), grow(rr[1], m.Right, m.Top), grow(rr[2], m.Right, m.Bottom), grow(rr[3], m.Left, m.Bottom)}
		}
		return r, rr
	case css.BoxAreaPaddingBox:
		return g.padding, g.rPadding
	case css.BoxAreaContentBox:
		return g.content, g.rContent
	}
	return g.border, g.rBorder
}

// shapeRadius resolves a circle/ellipse radius (closest-side is encoded as
// auto, farthest-side as none).
func shapeRadius(l css.Length, c, lo, hi, base float64) float64 {
	d0, d1 := math.Abs(c-lo), math.Abs(hi-c)
	switch l.Unit {
	case css.UnitAuto:
		return math.Min(d0, d1)
	case css.UnitNone:
		return math.Max(d0, d1)
	}
	return math.Max(0, fc.LengthOr(l, base, 0))
}

// basicShapePath builds the path of a basic shape (or plain geometry box)
// in absolute layout coordinates. ok is false for none/url() and for
// shapes that cannot be built.
func basicShapePath(b *Box, s *css.BasicShape) (*gfx.Path, gfx.FillRule, bool) {
	rule := gfx.NonZero
	if s.FillRule == css.FillRuleEvenodd {
		rule = gfx.EvenOdd
	}
	ref, refRadii := refBoxRect(b, s.Box, s.HasBox)
	w, h := ref.W(), ref.H()
	x0, y0 := ref.Min.X, ref.Min.Y
	p := gfx.NewPath()
	switch s.Kind {
	case css.ShapeBox:
		return roundRectPath(ref, refRadii), rule, true
	case css.ShapeInset:
		if len(s.Args) < 4 {
			return nil, rule, false
		}
		t := fc.LengthOr(s.Args[0], h, 0)
		r := fc.LengthOr(s.Args[1], w, 0)
		bt := fc.LengthOr(s.Args[2], h, 0)
		l := fc.LengthOr(s.Args[3], w, 0)
		// insets larger than the box are scaled down proportionally
		if l+r > w && l+r > 0 {
			f := w / (l + r)
			l, r = l*f, r*f
		}
		if t+bt > h && t+bt > 0 {
			f := h / (t + bt)
			t, bt = t*f, bt*f
		}
		rect := geom.Rect{Min: geom.Pt(x0+l, y0+t), Max: geom.Pt(x0+w-r, y0+h-bt)}
		var radii gfx.CornerRadii
		for i := 0; i < 4; i++ {
			radii[i] = geom.Pt(math.Max(0, fc.LengthOr(s.Radii[i].H, rect.W(), 0)), math.Max(0, fc.LengthOr(s.Radii[i].V, rect.H(), 0)))
		}
		if !radii.IsZero() {
			radii = radii.Normalized(rect.W(), rect.H())
		}
		return roundRectPath(rect, radii), rule, true
	case css.ShapeCircle, css.ShapeEllipse:
		cx := x0 + posOffset(s.Center.X, w)
		cy := y0 + posOffset(s.Center.Y, h)
		var rx, ry float64
		if s.Kind == css.ShapeCircle {
			var a css.Length = css.LengthAuto
			if len(s.Args) > 0 {
				a = s.Args[0]
			}
			switch a.Unit {
			case css.UnitAuto:
				rx = math.Min(math.Min(math.Abs(cx-x0), math.Abs(x0+w-cx)), math.Min(math.Abs(cy-y0), math.Abs(y0+h-cy)))
			case css.UnitNone:
				rx = math.Max(math.Max(math.Abs(cx-x0), math.Abs(x0+w-cx)), math.Max(math.Abs(cy-y0), math.Abs(y0+h-cy)))
			default:
				rx = math.Max(0, fc.LengthOr(a, math.Hypot(w, h)/math.Sqrt2, 0))
			}
			ry = rx
		} else {
			var a0, a1 css.Length = css.LengthAuto, css.LengthAuto
			if len(s.Args) > 1 {
				a0, a1 = s.Args[0], s.Args[1]
			}
			rx = shapeRadius(a0, cx, x0, x0+w, w)
			ry = shapeRadius(a1, cy, y0, y0+h, h)
		}
		if !(rx > 0) || !(ry > 0) {
			return p, rule, true // empty clip: nothing visible
		}
		p.EllipseShape(cx, cy, rx, ry)
		return p, rule, true
	case css.ShapePolygon:
		n := len(s.Points) / 2
		if n == 0 {
			return nil, rule, false
		}
		if n > maxPathCommands {
			n = maxPathCommands
		}
		for i := 0; i < n; i++ {
			x := x0 + fc.LengthOr(s.Points[2*i], w, 0)
			y := y0 + fc.LengthOr(s.Points[2*i+1], h, 0)
			if i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
		p.Close()
		return p, rule, true
	case css.ShapePath:
		pp, ok := parsePathData(s.Path)
		if !ok {
			return nil, rule, false
		}
		pp.Transform(geom.Translate(x0, y0))
		return pp, rule, true
	}
	return nil, rule, false
}

// clipPathNode returns the clip node for b's clip-path (basic shapes and
// geometry boxes), or nil.
func clipPathNode(b *Box, parent *clipNode, sp *spatial) *clipNode {
	s := &b.Style.ClipPath
	if s.Kind == css.ShapeNone || s.Kind == css.ShapeURL || b.kind == kindInline || b.kind == kindText {
		return nil
	}
	path, rule, ok := basicShapePath(b, s)
	if !ok {
		return nil
	}
	c := newClip(parent, sp, path.Bounds(), gfx.CornerRadii{})
	c.path, c.rule = path, rule
	if path.Empty() {
		c.rect = geom.Rect{}
	}
	return c
}

// localRef resolves a url() reference to an element of the document:
// "#id" or the document URL followed by "#id". It returns nil for other
// URLs (external resources).
func (t *Tree) localRef(u string) *dom.Node {
	if t.doc == nil {
		return nil
	}
	u = strings.TrimSpace(u)
	i := strings.IndexByte(u, '#')
	if i < 0 {
		return nil
	}
	if i > 0 {
		base := t.doc.URL
		if j := strings.IndexByte(base, '#'); j >= 0 {
			base = base[:j]
		}
		if u[:i] != base {
			if r, ok := t.doc.ResolveURL(u[:i]); !ok || r != base {
				return nil
			}
		}
	}
	id := u[i+1:]
	if id == "" {
		return nil
	}
	return t.doc.GetElementByID(id)
}

func isSVGElement(n *dom.Node, local string) bool {
	return n != nil && n.Type == dom.ElementNode && n.Namespace == dom.NamespaceSVG && n.LocalName == local
}

// svgClipAlpha renders the <clipPath> element el for box b into a coverage
// mask over device bounds rc (canvas transform m maps absolute layout
// coordinates to device pixels). nil means "clip everything".
func (p *painter) svgClipAlpha(b *Box, el *dom.Node, m geom.Matrix, rc image.Rectangle) *image.Alpha {
	if RenderSVG == nil || rc.Empty() {
		return nil
	}
	img := image.NewRGBA(rc)
	c := gfx.NewCanvas(img)
	bb := borderRect(b)
	user := m.Mul(geom.Translate(bb.Min.X, bb.Min.Y))
	if u, _ := el.GetAttribute("clipPathUnits"); strings.TrimSpace(u) == "objectBoundingBox" {
		user = user.Mul(geom.Scale(bb.W(), bb.H()))
	}
	vp := geom.RectXYWH(0, 0, bb.W(), bb.H())
	n := 0
	for ch := el.FirstChild; ch != nil && n < 1000; ch = ch.NextSibling {
		if ch.Type != dom.ElementNode {
			continue
		}
		n++
		c.SetTransform(user)
		RenderSVG(c, ch, p.t.r, p.t.res, vp)
	}
	return gfx.AlphaOf(img)
}
