package layout

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime/debug"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/gfx/filter"
	"browser/internal/geom"
)

// painter carries the state of one Paint call.
type painter struct {
	t     *Tree
	c     *gfx.Canvas
	base  geom.Matrix
	gen   int
	dirty geom.Rect

	// currently applied (spatial, clip) state for drawing items
	applied  bool
	curSp    *spatial
	curClip  *clipNode
	effects  []effect
	skipping int // depth of culled effect groups

	sel      selRange // Tree.Selection resolved for this paint
	selCache map[*dom.Node]selColors
}

type effect struct {
	it      *ditem
	pushed  bool
	clipped bool
}

// Paint paints the part of the document intersecting dirty (document
// coordinates, CSS px) onto c. The caller sets the canvas transform for the
// device pixel ratio and the viewport scroll offset; Paint draws in document
// coordinates.
func (t *Tree) Paint(c *gfx.Canvas, dirty geom.Rect) {
	if t == nil || c == nil || t.dl == nil {
		return
	}
	t.paintRange(c, dirty, 0, len(t.dl.items))
}

// paintRange paints display items [lo, hi). The range must not split an
// effect group (see layerSplit).
func (t *Tree) paintRange(c *gfx.Canvas, dirty geom.Rect, lo, hi int) {
	defer func() {
		if r := recover(); r != nil {
			// never let a painting bug take down the browser
			t.err = fmt.Errorf("paint panic: %v\n%s", r, debug.Stack())
		}
	}()
	t.paintGen++
	p := &painter{t: t, c: c, base: c.Transform(), gen: t.paintGen, dirty: dirty}
	if s := t.Selection; s != nil {
		p.sel = t.resolveRange(s.StartNode, s.StartOffset, s.EndNode, s.EndOffset)
	}
	if !finiteRect(dirty) || dirty.Empty() {
		p.dirty = geom.Rect{Min: geom.Pt(-1e7, -1e7), Max: geom.Pt(1e7, 1e7)}
	}
	c.Save()
	depth := c.SaveDepth()
	items := t.dl.items[lo:hi]
	for i := range items {
		it := &items[i]
		switch it.kind {
		case dPush:
			p.push(it)
		case dPop:
			p.pop()
		case dHit:
		default:
			if p.skipping > 0 {
				continue
			}
			if !p.visibleItem(it) {
				continue
			}
			p.apply(it.sp, it.clip)
			p.draw(it)
		}
	}
	p.unapply()
	for len(p.effects) > 0 {
		p.pop()
	}
	for c.SaveDepth() > depth {
		c.Restore()
	}
	c.Restore()
	c.SetTransform(p.base)
}

func finiteRect(r geom.Rect) bool {
	return finite(r.Min.X) && finite(r.Min.Y) && finite(r.Max.X) && finite(r.Max.Y)
}

// world returns the base transform combined with sp's world matrix.
func (p *painter) world(sp *spatial) geom.Matrix {
	return p.base.Mul(sp.worldMatrix(p.gen))
}

// docRect maps a rect in sp's space to document coordinates (bounding box).
func (p *painter) docRect(sp *spatial, r geom.Rect) geom.Rect {
	return sp.worldMatrix(p.gen).TransformRect(r)
}

func (p *painter) visibleItem(it *ditem) bool {
	if it.kind == dCanvas {
		return true
	}
	r := it.rect
	m := inkMargin(it)
	r = geom.Rect{Min: geom.Pt(r.Min.X-m, r.Min.Y-m), Max: geom.Pt(r.Max.X+m, r.Max.Y+m)}
	d := p.docRect(it.sp, r)
	return rectsIntersect(d, p.dirty)
}

// inkMargin returns how far an item may paint outside its rect.
func inkMargin(it *ditem) float64 {
	b := it.box
	if b == nil {
		return 0
	}
	cs := b.Style
	m := 2.0
	switch it.kind {
	case dBox:
		for _, s := range cs.BoxShadow {
			if !s.Inset {
				m = math.Max(m, math.Abs(s.OffsetX)+math.Abs(s.OffsetY)+s.Blur*1.5+math.Max(0, s.Spread))
			}
		}
	case dText, dInlineBox:
		cs = it.fr.style
		if cs == nil {
			cs = b.Style
		}
		for _, s := range cs.TextShadow {
			m = math.Max(m, math.Abs(s.OffsetX)+math.Abs(s.OffsetY)+s.Blur*1.5)
		}
		if it.fr.font != nil {
			m += it.fr.font.size // glyph overhang and decorations
		}
		for _, s := range cs.BoxShadow {
			m = math.Max(m, math.Abs(s.OffsetX)+math.Abs(s.OffsetY)+s.Blur*1.5+math.Max(0, s.Spread))
		}
	case dOutline:
		m += cs.OutlineWidth + math.Abs(cs.OutlineOffset)
	}
	return m
}

// apply sets the canvas transform and clip for drawing in spatial node sp
// with clip chain clip.
func (p *painter) apply(sp *spatial, clip *clipNode) {
	if p.applied && p.curSp == sp && p.curClip == clip {
		p.c.SetTransform(p.world(sp))
		return
	}
	p.unapply()
	p.c.Save()
	p.applied = true
	p.curSp, p.curClip = sp, clip
	p.applyClipChain(clip, p.clipFloor())
	p.c.SetTransform(p.world(sp))
}

// clipFloor returns the clip node already applied by the innermost pushed
// effect (clips at or above it need not be applied again).
func (p *painter) clipFloor() *clipNode {
	for i := len(p.effects) - 1; i >= 0; i-- {
		if p.effects[i].pushed {
			return p.effects[i].it.clip
		}
	}
	return nil
}

func (p *painter) applyClipChain(clip, floor *clipNode) {
	var chain []*clipNode
	for c := clip; c != nil; c = c.parent {
		if c == floor {
			break
		}
		chain = append(chain, c)
		if len(chain) > 256 {
			break
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		cn := chain[i]
		p.c.SetTransform(p.world(cn.sp))
		if cn.path != nil {
			p.c.ClipPath(cn.path, cn.rule)
		} else if cn.radii.IsZero() {
			p.c.ClipRect(cn.rect)
		} else {
			path := gfx.NewPath()
			path.RoundRect(cn.rect.Min.X, cn.rect.Min.Y, cn.rect.W(), cn.rect.H(), cn.radii)
			p.c.ClipPath(path, gfx.NonZero)
		}
	}
}

func (p *painter) unapply() {
	if p.applied {
		p.c.Restore()
		p.applied = false
		p.curSp, p.curClip = nil, nil
	}
}

func (p *painter) push(it *ditem) {
	if p.skipping > 0 {
		p.skipping++
		return
	}
	p.unapply()
	e := effect{it: it}
	if it.opacity <= 0 && len(it.filters) == 0 {
		// fully transparent group: skip its content
		p.skipping = 1
		p.effects = append(p.effects, e)
		return
	}
	p.c.Save()
	e.clipped = true
	p.applyClipChain(it.clip, p.clipFloor())
	p.c.SetTransform(p.world(it.sp))
	if len(it.filters) > 0 {
		// filters may paint outside the clip of the content (blur,
		// drop-shadow): the layer covers the current clip region.
	}
	var mask *image.Alpha
	if it.mask {
		var hidden bool
		mask, hidden = p.groupMask(it)
		if hidden {
			p.c.Restore()
			e.clipped = false
			p.skipping = 1
			p.effects = append(p.effects, e)
			return
		}
	}
	p.c.PushLayerWith(gfx.LayerOptions{Opacity: it.opacity, Op: it.blend, Mask: mask})
	e.pushed = true
	p.effects = append(p.effects, e)
}

func (p *painter) pop() {
	if p.skipping > 0 {
		p.skipping--
		if p.skipping > 0 {
			return
		}
		if n := len(p.effects); n > 0 {
			p.effects = p.effects[:n-1]
		}
		return
	}
	n := len(p.effects)
	if n == 0 {
		return
	}
	e := p.effects[n-1]
	p.effects = p.effects[:n-1]
	p.unapply()
	if e.pushed {
		if len(e.it.filters) > 0 {
			p.applyFilters(e.it)
		}
		p.c.PopLayer()
	}
	if e.clipped {
		p.c.Restore()
	}
}

// applyFilters applies CSS filter functions to the current layer image.
func (p *painter) applyFilters(it *ditem) {
	img := p.c.Target()
	if img == nil || img.Rect.Empty() {
		return
	}
	m := p.world(it.sp)
	scale := math.Sqrt(math.Abs(m.A*m.D - m.B*m.C))
	if !(scale > 0) {
		scale = 1
	}
	r := img.Rect
	cur := img
	for _, f := range it.filters {
		switch f.Kind {
		case css.FilterBlur:
			if f.Amount > 0 {
				cur = filter.GaussianBlur(cur, r, f.Amount*scale, f.Amount*scale, filter.EdgeNone)
			}
		case css.FilterBrightness:
			cur = filter.ColorMatrix(cur, r, filter.Brightness(f.Amount))
		case css.FilterContrast:
			cur = filter.ColorMatrix(cur, r, filter.Contrast(f.Amount))
		case css.FilterGrayscale:
			cur = filter.ColorMatrix(cur, r, filter.Grayscale(math.Min(1, f.Amount)))
		case css.FilterSepia:
			cur = filter.ColorMatrix(cur, r, filter.Sepia(math.Min(1, f.Amount)))
		case css.FilterSaturate:
			cur = filter.ColorMatrix(cur, r, filter.Saturate(f.Amount))
		case css.FilterHueRotate:
			cur = filter.ColorMatrix(cur, r, filter.HueRotate(f.Amount))
		case css.FilterInvert:
			cur = filter.ColorMatrix(cur, r, filter.Invert(math.Min(1, f.Amount)))
		case css.FilterOpacity:
			cur = filter.ColorMatrix(cur, r, filter.Opacity(math.Min(1, f.Amount)))
		case css.FilterDropShadow:
			s := f.Shadow
			col := nrgba(s.Color)
			dx, dy := m.A*s.OffsetX+m.C*s.OffsetY, m.B*s.OffsetX+m.D*s.OffsetY
			cur = filter.DropShadow(cur, r, dx, dy, s.Blur/2*scale, col)
		}
		if cur == nil {
			return
		}
	}
	if cur != img {
		copyInto(img, cur)
	}
}

func copyInto(dst, src *image.RGBA) {
	r := dst.Rect.Intersect(src.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		si := src.PixOffset(r.Min.X, y)
		copy(dst.Pix[di:di+4*r.Dx()], src.Pix[si:si+4*r.Dx()])
	}
}

func nrgba(c css.Color) color.NRGBA { return color.NRGBA{c.R, c.G, c.B, c.A} }

func solid(c css.Color) gfx.Solid { return gfx.Solid{R: c.R, G: c.G, B: c.B, A: c.A} }

func blendOp(m css.BlendMode) gfx.CompositeOp {
	switch m {
	case css.BlendModeMultiply:
		return gfx.Multiply
	case css.BlendModeScreen:
		return gfx.Screen
	case css.BlendModeOverlay:
		return gfx.Overlay
	case css.BlendModeDarken:
		return gfx.Darken
	case css.BlendModeLighten:
		return gfx.Lighten
	case css.BlendModeColorDodge:
		return gfx.ColorDodge
	case css.BlendModeColorBurn:
		return gfx.ColorBurn
	case css.BlendModeHardLight:
		return gfx.HardLight
	case css.BlendModeSoftLight:
		return gfx.SoftLight
	case css.BlendModeDifference:
		return gfx.Difference
	case css.BlendModeExclusion:
		return gfx.Exclusion
	case css.BlendModeHue:
		return gfx.Hue
	case css.BlendModeSaturation:
		return gfx.Saturation
	case css.BlendModeColor:
		return gfx.Color
	case css.BlendModeLuminosity:
		return gfx.Luminosity
	case css.BlendModePlusLighter:
		return gfx.Lighter
	}
	return gfx.SourceOver
}

// draw paints one display item (transform and clip already applied).
func (p *painter) draw(it *ditem) {
	b := it.box
	switch it.kind {
	case dCanvas:
		p.paintCanvasBackground(it)
	case dBox:
		if !visible(b) {
			return
		}
		p.paintBoxDecorations(b, it.rect, it.opacity == -1)
	case dInlineBox:
		if !visible(b) {
			return
		}
		p.paintInlineBox(it)
	case dText:
		if it.fr.style != nil && it.fr.style.Visibility != css.VisibilityVisible {
			return
		}
		p.paintText(it)
	case dReplaced:
		if !visible(b) {
			return
		}
		p.paintReplaced(b)
	case dOutline:
		p.paintOutline(b, it.rect)
	case dTableBorders:
		if !visible(b) {
			return
		}
		p.paintTableBorders(b)
	case dScrollbars:
		if b != nil && !visible(b) {
			return
		}
		p.paintScrollbars(b)
	}
}

// deviceScale returns the current transform's uniform scale factor.
func (p *painter) deviceScale() float64 {
	m := p.c.Transform()
	s := math.Sqrt(math.Abs(m.A*m.D - m.B*m.C))
	if !(s > 0) || math.IsInf(s, 0) {
		return 1
	}
	return s
}
