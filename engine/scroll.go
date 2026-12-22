package engine

import (
	"math"

	"browser/css"
	"browser/dom"
	"browser/internal/geom"
	"browser/platform"
)

var ptZero = geom.Point{}

// scrollTo scrolls the viewport (document coordinates, clamped).
func (ds *docState) scrollTo(x, y float64) {
	t := ds.layoutTree()
	if t == nil {
		return
	}
	vp := ds.viewport()
	w, h := t.DocumentSize()
	x = math.Max(0, math.Min(x, w-vp.W))
	y = math.Max(0, math.Min(y, h-vp.H))
	if math.IsNaN(x) {
		x = 0
	}
	if math.IsNaN(y) {
		y = 0
	}
	t.SetScroll(nil, x, y)
	x, y = t.ScrollPosition(nil)
	if x == ds.scrollX && y == ds.scrollY {
		return
	}
	ds.scrollX, ds.scrollY = x, y
	ds.pendingScroll(nil)
	if ds.parent == nil {
		ds.p.scrolled = true // the tile cache composites; no content change
	} else {
		ds.p.dirty = true
	}
}

func (ds *docState) pendingScroll(n *dom.Node) {
	if fs, ok := ds.win.(interface{ FireScroll(n *dom.Node) }); ok {
		fs.FireScroll(n)
		return
	}
	if ds.in.scrollEvents == nil {
		ds.in.scrollEvents = map[*dom.Node]bool{}
	}
	ds.in.scrollEvents[n] = true
}

// fireScrollEvents dispatches pending scroll events (rendering step).
func (ds *docState) fireScrollEvents() {
	if len(ds.in.scrollEvents) == 0 {
		return
	}
	evs := ds.in.scrollEvents
	ds.in.scrollEvents = nil
	for n := range evs {
		if n == nil {
			ev := dom.NewEvent("scroll", true, false)
			ds.dispatch(&ds.doc.Node, ev)
		} else if n.IsConnected() {
			ds.dispatch(n, dom.NewEvent("scroll", false, false))
		}
	}
}

func (ds *docState) setElementScroll(n *dom.Node, x, y float64) {
	if n == nil || n == ds.doc.DocumentElement() || n == ds.doc.Body() && ds.doc.Mode == dom.Quirks {
		ds.scrollTo(x, y)
		return
	}
	t := ds.layoutTree()
	if t == nil {
		return
	}
	ox, oy := t.ScrollPosition(n)
	t.SetScroll(n, x, y)
	nx, ny := t.ScrollPosition(n)
	if nx == ox && ny == oy {
		return
	}
	ds.elemScroll[n] = [2]float64{nx, ny}
	ds.elemScrollGen++
	ds.pendingScroll(n)
	ds.p.dirty = true
}

func scrollableStyle(o css.Overflow) bool {
	return o == css.OverflowAuto || o == css.OverflowScroll
}

// scrollBy scrolls the nearest scroll container of start that can move
// in the requested direction, else the viewport.
func (ds *docState) scrollBy(start *dom.Node, dx, dy float64) {
	t := ds.layoutTree()
	if t == nil {
		return
	}
	root, body := ds.doc.DocumentElement(), ds.doc.Body()
	depth := 0
	for n := start; n != nil && depth < 1000; n = n.Parent {
		depth++
		if n.Type != dom.ElementNode || n == root || n == body {
			continue
		}
		cs := ds.res.Style(n)
		if cs == nil {
			continue
		}
		sw, sh, cw, ch := t.ScrollInfo(n)
		x, y := t.ScrollPosition(n)
		canY := scrollableStyle(cs.OverflowY) && sh > ch+0.5 && (dy > 0 && y < sh-ch-0.5 || dy < 0 && y > 0.5)
		canX := scrollableStyle(cs.OverflowX) && sw > cw+0.5 && (dx > 0 && x < sw-cw-0.5 || dx < 0 && x > 0.5)
		if canY || canX {
			ds.setElementScroll(n, x+dx, y+dy)
			return
		}
	}
	ds.scrollTo(ds.scrollX+dx, ds.scrollY+dy)
}

func (ds *docState) scrollIntoView(n *dom.Node) {
	t := ds.layoutTree()
	if t == nil {
		return
	}
	bb, ok := t.BorderBox(n)
	if !ok {
		return
	}
	ds.scrollTo(bb.Min.X-0, bb.Min.Y)
	if ds.scrollX > 0 && bb.Max.X <= ds.viewport().W {
		ds.scrollTo(0, ds.scrollY)
	}
}

func (ds *docState) scrollIntoViewIfNeeded(n *dom.Node) {
	t := ds.layoutTree()
	if t == nil {
		return
	}
	bb, ok := t.BorderBox(n)
	if !ok {
		return
	}
	vp := ds.viewport()
	if bb.Min.Y >= ds.scrollY && bb.Max.Y <= ds.scrollY+vp.H {
		return
	}
	ds.scrollTo(ds.scrollX, bb.Min.Y-(vp.H-bb.H())/2)
}

func (ds *docState) handleWheel(e platform.WheelEvent) {
	in := &ds.in
	dpr := ds.p.dpr
	in.mx, in.my = float64(e.X)/dpr, float64(e.Y)/dpr
	if in.popup != nil {
		in.popup = nil
		ds.p.dirty = true
	}
	if child, r := ds.frameAt(in.mx, in.my); child != nil {
		ce := e
		ce.X = e.X - int(math.Round(r.Min.X*dpr))
		ce.Y = e.Y - int(math.Round(r.Min.Y*dpr))
		child.in.mods = e.Mods
		child.handleWheel(ce)
		return
	}
	target, local := ds.hit(in.mx, in.my)
	dx, dy := e.DX, e.DY
	switch e.DeltaMode {
	case platform.DeltaLine:
		dx, dy = dx*lineScroll, dy*lineScroll
	case platform.DeltaPage:
		vp := ds.viewport()
		dx, dy = dx*vp.W, dy*vp.H
	}
	d := ds.mouseDetail(0, local)
	d.DeltaX, d.DeltaY, d.DeltaMode = e.DX, e.DY, e.DeltaMode
	ev := mouseEvent("wheel", true, true, d, "WheelEvent")
	if !ds.dispatch(target, ev) || !ds.current() {
		return
	}
	ds.scrollBy(target, dx, dy)
	ds.updateCursorStatus()
}

// startScrollbarDrag starts dragging a scrollbar thumb (or pages on a
// track click) if the pointer is on one. Returns true if consumed.
func (ds *docState) startScrollbarDrag() bool {
	t := ds.layoutTree()
	if t == nil {
		return false
	}
	in := &ds.in
	vp := ds.viewport()
	docW, docH := t.DocumentSize()
	rootCS := ds.res.Style(ds.doc.DocumentElement())
	hidden := func(o css.Overflow) bool { return o == css.OverflowHidden || o == css.OverflowClip }
	if docH > vp.H+0.5 && in.mx >= vp.W-scrollbarHitW && (rootCS == nil || !hidden(rootCS.OverflowY)) {
		return ds.barPress(nil, true, in.my, vp.H, docH, ds.scrollY, 0)
	}
	if docW > vp.W+0.5 && in.my >= vp.H-scrollbarHitW && (rootCS == nil || !hidden(rootCS.OverflowX)) {
		return ds.barPress(nil, false, in.mx, vp.W, docW, ds.scrollX, 0)
	}
	// element scrollbars
	target, _ := ds.hit(in.mx, in.my)
	px, py := in.mx+ds.scrollX, in.my+ds.scrollY
	for n := target; n != nil; n = n.Parent {
		if n.Type != dom.ElementNode || n == ds.doc.DocumentElement() || n == ds.doc.Body() {
			continue
		}
		cs := ds.res.Style(n)
		if cs == nil {
			continue
		}
		sw, sh, cw, ch := t.ScrollInfo(n)
		bb, ok := t.BorderBox(n)
		if !ok {
			continue
		}
		pad := bb.Inset(cs.BorderTopWidth, cs.BorderRightWidth, cs.BorderBottomWidth, cs.BorderLeftWidth)
		x, y := t.ScrollPosition(n)
		if scrollableStyle(cs.OverflowY) && sh > ch+0.5 && px >= pad.Max.X-scrollbarHitW && px <= pad.Max.X && py >= pad.Min.Y && py <= pad.Max.Y {
			return ds.barPress(n, true, py-pad.Min.Y, pad.H(), sh, y, x)
		}
		if scrollableStyle(cs.OverflowX) && sw > cw+0.5 && py >= pad.Max.Y-scrollbarHitW && py <= pad.Max.Y && px >= pad.Min.X && px <= pad.Max.X {
			return ds.barPress(n, false, px-pad.Min.X, pad.W(), sw, x, y)
		}
	}
	return false
}

// barPress handles a press at pos along a scrollbar of length track for
// content size total and current scroll cur.
func (ds *docState) barPress(n *dom.Node, vertical bool, pos, track, total, cur, other float64) bool {
	if total <= track {
		return false
	}
	th := math.Max(20, track*track/total)
	tpos := (track - th) * cur / (total - track)
	in := &ds.in
	apply := func(v float64) {
		if n == nil {
			if vertical {
				ds.scrollTo(ds.scrollX, v)
			} else {
				ds.scrollTo(v, ds.scrollY)
			}
		} else if vertical {
			ds.setElementScroll(n, other, v)
		} else {
			ds.setElementScroll(n, v, other)
		}
	}
	if pos >= tpos && pos <= tpos+th {
		ptr := in.my
		if !vertical {
			ptr = in.mx
		}
		in.drag = &scrollDrag{node: n, vertical: vertical, startPos: ptr, startScr: cur, ratio: (total - track) / math.Max(1, track-th)}
		return true
	}
	page := track * 0.875
	if pos < tpos {
		apply(cur - page)
	} else {
		apply(cur + page)
	}
	return true
}

func (ds *docState) dragScroll() {
	d := ds.in.drag
	ptr := ds.in.my
	if !d.vertical {
		ptr = ds.in.mx
	}
	v := d.startScr + (ptr-d.startPos)*d.ratio
	if d.node == nil {
		if d.vertical {
			ds.scrollTo(ds.scrollX, v)
		} else {
			ds.scrollTo(v, ds.scrollY)
		}
		return
	}
	t := ds.layoutTree()
	if t == nil {
		return
	}
	x, y := t.ScrollPosition(d.node)
	if d.vertical {
		ds.setElementScroll(d.node, x, v)
	} else {
		ds.setElementScroll(d.node, v, y)
	}
}
