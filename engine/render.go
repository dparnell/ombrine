package engine

import (
	"context"
	"image"
	"math"
	"time"

	"browser/dom"
	"browser/gfx"
	"browser/internal/geom"
	"browser/layout"
)

const renderBlockLimit = 3 * time.Second

// layoutTree brings style and layout up to date and returns the tree.
func (ds *docState) layoutTree() *layout.Tree {
	if ds.unloaded {
		return ds.tree
	}
	vp := ds.viewport()
	if ds.tree != nil && ds.treeVer == ds.doc.Version && ds.treeRes == ds.resGen && ds.treeVP == vp {
		return ds.tree
	}
	if ds.layoutBusy {
		return ds.tree
	}
	ds.layoutBusy = true
	defer func() { ds.layoutBusy = false }()
	if ds.treeVP != vp {
		ds.res.SetMedia(ds.mediaEnv())
	}
	ver, res := ds.doc.Version, ds.resGen
	ds.harvestScroll()
	var t *layout.Tree
	ds.p.safely("layout", func() { t = layout.Layout(ds.doc, ds.res, provider{ds}, vp) })
	if t == nil {
		return ds.tree
	}
	for n, s := range ds.elemScroll {
		if n.IsConnected() {
			t.SetScroll(n, s[0], s[1])
		} else {
			delete(ds.elemScroll, n)
		}
	}
	t.SetScroll(nil, ds.scrollX, ds.scrollY)
	if ds.parseDone || ds.loadFired {
		ds.scrollX, ds.scrollY = t.ScrollPosition(nil)
	}
	ds.tree, ds.treeVer, ds.treeRes, ds.treeVP = t, ver, res, vp
	return t
}

// harvestScroll records element scroll offsets of the current tree (also
// those set directly by script through the tree) so they survive relayout.
func (ds *docState) harvestScroll() {
	old := ds.tree
	if old == nil || old.Root == nil {
		return
	}
	stack := []*layout.Box{old.Root}
	seen := 0
	root, body := ds.doc.DocumentElement(), ds.doc.Body()
	for len(stack) > 0 && seen < 500000 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		seen++
		if n := b.Node; n != nil && n.Type == dom.ElementNode && len(b.Kids) > 0 && n != root && n != body {
			if x, y := old.ScrollPosition(n); x != 0 || y != 0 {
				ds.elemScroll[n] = [2]float64{x, y}
			} else if _, ok := ds.elemScroll[n]; ok {
				delete(ds.elemScroll, n)
			}
		}
		stack = append(stack, b.Kids...)
	}
}

// renderBlocked reports whether painting waits for stylesheets.
func (ds *docState) renderBlocked() bool {
	if ds.loadFired || time.Since(ds.start) > renderBlockLimit {
		return false
	}
	for _, sl := range ds.sheets {
		if !sl.applied {
			return true
		}
	}
	return ds.doc.Body() == nil && !ds.parseDone
}

func (p *Page) wantsFrame() bool {
	ds := p.cur
	if ds == nil {
		return false
	}
	if ds.in.caretVisible() && ds.in.blinkPhase() != ds.in.paintedPhase {
		return true
	}
	return p.dirty || ds.win.HasAnimationFrameCallbacks() || ds.doc.Version != ds.frameVer || ds.resGen != ds.frameRes ||
		len(ds.in.scrollEvents) > 0
}

// maybeRender runs a rendering step if one is due.
func (p *Page) maybeRender(force bool) bool {
	if !force && (!p.wantsFrame() || time.Since(p.lastFrame) < frameInterval) {
		return false
	}
	p.lastFrame = time.Now()
	p.safely("render", p.renderStep)
	return true
}

func (p *Page) renderStep() {
	ds := p.cur
	if ds == nil {
		return
	}
	ds.fireScrollEvents()
	if ds.win.HasAnimationFrameCallbacks() {
		ts := float64(time.Since(ds.start).Microseconds()) / 1000
		ds.win.RunAnimationFrameCallbacks(ts)
		ds.checkpoint()
		if p.cur != ds {
			return
		}
	}
	if ds.doc.Version != ds.titleVer {
		ds.titleVer = ds.doc.Version
		t := ds.doc.Title()
		if t != p.title {
			p.title = t
			if p.cfg.OnTitle != nil {
				p.cfg.OnTitle(t)
			}
		}
	}
	if ds.renderBlocked() {
		return
	}
	tree := ds.layoutTree()
	p.dirty = false
	ds.frameVer, ds.frameRes = ds.doc.Version, ds.resGen
	ds.in.paintedPhase = ds.in.blinkPhase()
	if p.cfg.OnFrame == nil || tree == nil {
		return
	}
	img := p.paintFrame(ds, tree)
	p.frames++
	p.cfg.OnFrame(img, img.Bounds())
}

// paintFrame paints the viewport into the page's frame buffer.
func (p *Page) paintFrame(ds *docState, tree *layout.Tree) *image.RGBA {
	w, h := p.devW, p.devH
	if p.frame == nil || p.frame.Rect.Dx() != w || p.frame.Rect.Dy() != h {
		p.frame = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	ds.paintInto(p.frame, tree, ds.scrollX, ds.scrollY, true)
	return p.frame
}

// paintInto paints the document with the given scroll offset; overlays
// adds caret, selection and popups.
func (ds *docState) paintInto(img *image.RGBA, tree *layout.Tree, sx, sy float64, overlays bool) {
	fillWhite(img)
	dpr := ds.p.dpr
	vw, vh := float64(img.Rect.Dx())/dpr, float64(img.Rect.Dy())/dpr
	c := gfx.NewCanvas(img)
	c.SetTransform(geom.Scale(dpr, dpr).Mul(geom.Translate(-sx, -sy)))
	c.Save()
	tree.Paint(c, geom.RectXYWH(sx, sy, vw, vh))
	c.Restore()
	if !overlays {
		return
	}
	c = gfx.NewCanvas(img)
	c.SetTransform(geom.Scale(dpr, dpr).Mul(geom.Translate(-sx, -sy)))
	ds.paintEditing(c)
	c.SetTransform(geom.Scale(dpr, dpr))
	ds.paintPopup(c)
}

func fillWhite(img *image.RGBA) {
	pix := img.Pix
	if len(pix) == 0 {
		return
	}
	row := img.Rect.Dx() * 4
	for i := 0; i < row && i < len(pix); i++ {
		pix[i] = 0xff
	}
	for y := 1; y < img.Rect.Dy(); y++ {
		copy(pix[y*img.Stride:y*img.Stride+row], pix[:row])
	}
}

// paintEditing paints the selection and caret of the focused text field.
func (ds *docState) paintEditing(c *gfx.Canvas) {
	in := &ds.in
	n := in.editNode
	if n == nil || !n.IsConnected() || ds.doc.Focused() != n {
		return
	}
	g, ok := ds.fieldGeometry(n)
	if !ok {
		return
	}
	r := ds.syncEdit(n)
	c.Save()
	c.ClipRect(g.content.Inset(-2, -2, -2, -2))
	s0, s1 := in.selection()
	if s0 != s1 {
		a := ds.caretRect(n, g, r, s0)
		b := ds.caretRect(n, g, r, s1)
		sel := gfx.SolidRGBA(51, 144, 255, 90)
		if a.Min.Y == b.Min.Y {
			c.FillRect(geom.Rect{Min: a.Min, Max: geom.Pt(b.Min.X, b.Max.Y)}, sel)
		} else {
			c.FillRect(geom.Rect{Min: a.Min, Max: geom.Pt(g.content.Max.X, a.Max.Y)}, sel)
			c.FillRect(geom.Rect{Min: geom.Pt(g.content.Min.X, a.Max.Y), Max: geom.Pt(g.content.Max.X, b.Min.Y)}, sel)
			c.FillRect(geom.Rect{Min: geom.Pt(g.content.Min.X, b.Min.Y), Max: geom.Pt(b.Min.X, b.Max.Y)}, sel)
		}
	}
	on := in.winFocused && in.blinkPhase() == 0
	if on && s0 == s1 && !n.IsReadOnly() {
		cr := ds.caretRect(n, g, r, in.caret)
		cr.Max.X = cr.Min.X + math.Max(1, 1/ds.p.dpr)
		col := gfx.SolidRGBA(0, 0, 0, 255)
		if cs := g.cs; cs != nil {
			cc := cs.Color
			if !cs.CaretColor.Auto {
				cc = cs.CaretColor.Color
			}
			col = gfx.SolidRGBA(cc.R, cc.G, cc.B, 255)
		}
		c.FillRect(cr, col)
	}
	c.Restore()
}

// ---------------------------------------------------------------------------
// Screenshots and idle detection

// WaitIdle waits until the current document fired load, no fetches are in
// flight and the task queue has been quiet for a short while.
func (p *Page) WaitIdle(ctx context.Context) error {
	quiet := 0
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.done:
			return ErrClosed
		case <-tick.C:
		}
		idle := false
		ok := p.do(ctx, "probe", func(d *Doc) {
			ds := d.ds
			p.mu.Lock()
			nav := p.nav
			p.mu.Unlock()
			idle = ds != nil && nav == nil && (ds.loadFired || ds.aborted) && p.fetch.inflight.Load() == 0 &&
				time.Since(p.busyUntil) > 30*time.Millisecond
		})
		if !ok {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrClosed
		}
		if idle {
			quiet++
			if quiet >= 3 {
				return nil
			}
		} else {
			quiet = 0
		}
	}
}

// Screenshot waits for load and idle (bounded by ctx) and returns the
// viewport rendered at the current DPR. If ctx expires first, whatever is
// rendered so far is returned.
func (p *Page) Screenshot(ctx context.Context) (*image.RGBA, error) {
	return p.capture(ctx, false)
}

// ScreenshotFull is Screenshot of the whole document height (capped at
// 16384 CSS px).
func (p *Page) ScreenshotFull(ctx context.Context) (*image.RGBA, error) {
	return p.capture(ctx, true)
}

func (p *Page) capture(ctx context.Context, full bool) (*image.RGBA, error) {
	_ = p.WaitIdle(ctx)
	return p.Snapshot(full)
}

// Snapshot renders the current state immediately (no waiting for load).
func (p *Page) Snapshot(full bool) (*image.RGBA, error) {
	ch := make(chan *image.RGBA, 1)
	if !p.post("rendering", func() {
		var out *image.RGBA
		p.safely("snapshot", func() { out = p.snapshot(full) })
		ch <- out
	}) {
		return nil, ErrClosed
	}
	t := time.NewTimer(15 * time.Second)
	defer t.Stop()
	select {
	case img := <-ch:
		if img == nil {
			return nil, ErrClosed
		}
		return img, nil
	case <-t.C:
		return nil, context.DeadlineExceeded
	case <-p.done:
		return nil, ErrClosed
	}
}

func (p *Page) snapshot(full bool) *image.RGBA {
	ds := p.cur
	w, h := p.devW, p.devH
	if ds == nil {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		fillWhite(img)
		return img
	}
	ds.fireScrollEvents()
	if ds.win.HasAnimationFrameCallbacks() {
		ds.win.RunAnimationFrameCallbacks(float64(time.Since(ds.start).Microseconds()) / 1000)
		ds.checkpoint()
	}
	tree := ds.layoutTree()
	if tree == nil {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		fillWhite(img)
		return img
	}
	if !full {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		ds.paintInto(img, tree, ds.scrollX, ds.scrollY, true)
		return img
	}
	_, dh := tree.DocumentSize()
	dh = math.Min(math.Max(dh, ds.viewport().H), 16384)
	hpx := int(math.Ceil(dh * p.dpr))
	if int64(w)*int64(hpx) > 120_000_000 {
		hpx = 120_000_000 / w
	}
	img := image.NewRGBA(image.Rect(0, 0, w, hpx))
	ox, oy := ds.scrollX, ds.scrollY
	tree.SetScroll(nil, 0, 0)
	ds.paintInto(img, tree, 0, 0, false)
	tree.SetScroll(nil, ox, oy)
	return img
}
