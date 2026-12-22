package layout

import (
	"math"

	"browser/css"
	"browser/layout/fc"
)

// establishesAbsCBForFixed reports properties that make a box the
// containing block of fixed-position descendants.
func establishesFixedCB(b *Box) bool {
	cs := b.Style
	if len(cs.Transform) > 0 || !cs.Translate.None || !cs.Rotate.None || !cs.Scale.None {
		return true
	}
	if len(cs.Filter) > 0 || !cs.Perspective.IsNone() && cs.Perspective.Unit != 0 && cs.Perspective.Unit != css.UnitNone {
		return true
	}
	if cs.Contain&(css.ContainLayout|css.ContainPaint) != 0 {
		return true
	}
	for _, w := range cs.WillChange {
		if w == "transform" || w == "filter" || w == "perspective" {
			return true
		}
	}
	return false
}

// absCB returns the containing block box of abspos box c (nil = initial
// containing block / viewport).
func absCB(c *Box) *Box {
	for p := c.Parent; p != nil; p = p.Parent {
		if establishesFixedCB(p) {
			return p
		}
		if !c.fixed && p.isPositioned() {
			return p
		}
	}
	return nil
}

func (l *lctx) registerAbs(c *Box) {
	cb := absCB(c)
	q := l.absq[cb]
	for _, x := range q {
		if x == c {
			return
		}
	}
	l.absq[cb] = append(q, c)
}

func (l *lctx) isAbsCB(b *Box) bool { return len(l.absq[b]) > 0 }

// absBlockStatic reports whether an abspos box in inline content was
// originally block-level (static position at the start of the next line).
func (l *lctx) absBlockStatic(c *Box) bool {
	return false
}

// layoutAbsFor lays out the abspos boxes whose containing block is cb.
func (l *lctx) layoutAbsFor(cb *Box) {
	for guard := 0; guard < 64; guard++ {
		q := l.absq[cb]
		if len(q) == 0 {
			return
		}
		delete(l.absq, cb)
		for _, c := range q {
			l.layoutAbs(c, cb)
		}
	}
}

// cbRect returns the containing block rectangle (padding box) of cb in cb's
// own coordinate space; for cb == nil the initial containing block in
// document coordinates.
func (l *lctx) cbRect(cb *Box) (x, y, w, h float64) {
	if cb == nil {
		return 0, 0, l.vp.W, l.vp.H
	}
	if cb.kind == kindInline {
		var g geom4
		root := cb.ifcRoot
		if root != nil {
			for _, ln := range root.lines {
				for _, fr := range ln.frags {
					if fr.kind == fragBox && fr.box == cb {
						g = g.union(geom4{fr.x, fr.y, fr.x + fr.w, fr.y + fr.h})
					}
				}
			}
		}
		l.resolveEdges(cb, 0)
		return g.x0 + cb.border.Left, g.y0 + cb.border.Top, math.Max(0, g.x1-g.x0-cb.border.H()), math.Max(0, g.y1-g.y0-cb.border.V())
	}
	return cb.border.Left, cb.border.Top, math.Max(0, cb.W-cb.border.H()), math.Max(0, cb.H-cb.border.V())
}

// offsetTo returns the offset of box p's origin relative to ancestor a's
// origin (a == nil: document).
func offsetTo(p, a *Box) (float64, float64) {
	x, y := 0.0, 0.0
	for b := p; b != nil && b != a; b = b.Parent {
		x += b.X
		y += b.Y
	}
	return x, y
}

// layoutAbs lays out absolutely positioned box c (CSS 2.1 §10.3.7, §10.6.4).
func (l *lctx) layoutAbs(c *Box, cb *Box) {
	rx, ry, cbW, cbH := l.cbRect(cb)
	if cb != nil && cb.kind == kindGrid && c.Parent == cb && cb.gridAbs != nil {
		// the grid area named by the child's placement is its containing block
		a := cb.gridAbs(c.Style)
		x0, y0, x1, y1 := rx, ry, rx+cbW, ry+cbH
		cx, cy := cb.contentX(), cb.contentY()
		if a.HasX0 {
			x0 = cx + a.X0
		}
		if a.HasX1 {
			x1 = cx + a.X1
		}
		if a.HasY0 {
			y0 = cy + a.Y0
		}
		if a.HasY1 {
			y1 = cy + a.Y1
		}
		rx, ry, cbW, cbH = x0, y0, math.Max(0, x1-x0), math.Max(0, y1-y0)
	}
	px, py := offsetTo(c.Parent, cb)
	sx := px + c.staticX - rx // static position relative to the CB padding box
	sy := py + c.staticY - ry
	cs := c.Style
	c.lastCBW = cbW
	l.resolveEdges(c, cbW)
	_, autoMR, _, autoML := autoMargins(cs)
	autoMT, _, autoMB, _ := autoMargins(cs)
	left, okL := fc.Length(cs.Left, cbW)
	right, okR := fc.Length(cs.Right, cbW)
	top, okT := fc.Length(cs.Top, cbH)
	bottom, okB := fc.Length(cs.Bottom, cbH)
	rtl := c.Parent != nil && c.Parent.Style.Direction == css.DirectionRtl

	// horizontal
	var w float64
	specW, okW := l.specW(c, cbW)
	if c.kind == kindReplaced {
		w, _ = l.replacedSize(c, cbW, cbH)
		okW = true
		specW = w
	}
	if c.kind == kindTableWrapper {
		avail := cbW
		if okL {
			avail -= left
		}
		if okR {
			avail -= right
		}
		w = l.tableWrapperWidth(c, cbW, avail)
		okW = true
		specW = w
	}
	lo, hi := l.minMaxW(c, cbW)
	if okW && c.kind != kindReplaced && c.kind != kindTableWrapper {
		specW = fc.ClampSize(specW, lo, hi)
	}
	mh := c.margin.H()
	switch {
	case !okL && !okR:
		if rtl {
			// static position from the right
			if !okW {
				w = l.shrinkWidth(c, cbW, math.Max(0, sx))
			} else {
				w = specW
			}
			left = sx - w - mh
		} else {
			left = sx
			if !okW {
				w = l.shrinkWidth(c, cbW, math.Max(0, cbW-left))
			} else {
				w = specW
			}
		}
	case !okW && okL && okR:
		w = cbW - left - right - mh
		w = math.Max(w, c.border.H()+c.padding.H())
		if autoML || autoMR {
			// auto margins are 0 when width is auto
		}
		w = fc.ClampSize(w, lo, hi)
	case !okW && okL:
		w = l.shrinkWidth(c, cbW, math.Max(0, cbW-left))
	case !okW && okR:
		w = l.shrinkWidth(c, cbW, math.Max(0, cbW-right))
		left = cbW - right - w - mh
	default:
		w = specW
		switch {
		case !okL:
			left = cbW - right - w - mh
		case !okR:
		default:
			free := cbW - left - right - w - mh
			switch {
			case autoML && autoMR:
				if free < 0 && !rtl {
					c.margin.Right += free
				} else {
					c.margin.Left += free / 2
					c.margin.Right += free / 2
				}
			case autoML:
				c.margin.Left += free
			case autoMR:
				c.margin.Right += free
			default:
				if rtl {
					left += free
				}
			}
		}
	}
	c.W = clampf(w)

	// vertical: lay out content first when the height depends on it
	forced := -1.0
	specH, okH := l.specH(c, cbH)
	if c.kind == kindReplaced {
		_, specH = l.replacedSize(c, cbW, cbH)
		okH = true
	}
	mv := c.margin.V()
	if !okH && okT && okB {
		forced = cbH - top - bottom - mv
		loH, hiH := l.minMaxH(c, cbH)
		forced = fc.ClampSize(math.Max(forced, c.border.V()+c.padding.V()), loH, hiH)
	}
	c.H = 0
	if forced >= 0 {
		c.H = forced
	}
	l.layoutInside(c, nil, 0, 0, cbH, forced)
	h := c.H
	if okH {
		_ = specH
	}
	switch {
	case !okT && !okB:
		top = sy
	case !okT:
		top = cbH - bottom - h - mv
	case okT && okB && okH:
		free := cbH - top - bottom - h - mv
		switch {
		case autoMT && autoMB:
			c.margin.Top += free / 2
			c.margin.Bottom += free / 2
		case autoMT:
			c.margin.Top += free
		case autoMB:
			c.margin.Bottom += free
		}
	}
	c.X = rx + left + c.margin.Left - px
	c.Y = ry + top + c.margin.Top - py
}

// processInlineCBs lays out abspos boxes whose containing block is an
// inline box of root's inline formatting context.
func (l *lctx) processInlineCBs(root *Box) {
	if root.ifc == nil || len(l.absq) == 0 {
		return
	}
	for _, it := range root.ifc.items {
		if it.kind == itOpen && len(l.absq[it.box]) > 0 {
			l.layoutAbsFor(it.box)
		}
	}
}
