package layout

import (
	"math"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/gfx/text"
	"browser/internal/geom"
)

// paintText paints a text fragment with its shadows and decorations.
func (p *painter) paintText(it *ditem) {
	fr := it.fr
	cs := fr.style
	if cs == nil {
		cs = it.box.Style
	}
	if len(fr.glyphs) == 0 && len(fr.decos) == 0 {
		return
	}
	col := cs.Color
	ox := it.ox + fr.x
	base := it.oy + fr.baseline
	origin := geom.Pt(ox, base)
	// shadows (first shadow on top: paint in reverse)
	for i := len(cs.TextShadow) - 1; i >= 0; i-- {
		s := cs.TextShadow[i]
		if s.Color.IsTransparent() {
			continue
		}
		if s.Blur <= 0 {
			p.drawRun(fr, geom.Pt(ox+s.OffsetX, base+s.OffsetY), s.Color)
			p.paintDecorations(it, s.OffsetX, s.OffsetY, &s.Color)
			continue
		}
		p.shadowRun(fr, origin, s)
	}
	// selection highlight (below the text)
	var selRect geom.Rect
	var selColor *css.Color
	if p.sel.ok {
		if a, b, ok := p.t.fragSelection(fr, p.sel); ok {
			x0, x1 := fragXAt(fr, a), fragXAt(fr, b)
			if x1 < x0 {
				x0, x1 = x1, x0
			}
			selRect = geom.Rect{Min: geom.Pt(ox+x0, it.oy+fr.y), Max: geom.Pt(ox+x1, it.oy+fr.y+fr.h)}
			bg, fg := p.selectionColors(it.box, cs)
			if !bg.IsTransparent() {
				p.c.FillRect(selRect, solid(bg))
			}
			selColor = fg
		}
	}
	// underline and overline are painted below the text, line-through above
	p.paintDecorationsKind(it, 0, 0, nil, css.TextDecorationUnderline|css.TextDecorationOverline)
	p.drawRun(fr, origin, col)
	if selColor != nil && !selRect.Empty() {
		p.c.Save()
		p.c.ClipRect(selRect)
		p.drawRun(fr, origin, *selColor)
		p.c.Restore()
	}
	p.paintDecorationsKind(it, 0, 0, nil, css.TextDecorationLineThrough)
}

// selectionColors returns the ::selection background and the selected
// text color (nil: unchanged) for text of box b with style cs.
func (p *painter) selectionColors(b *Box, cs *css.ComputedStyle) (css.Color, *css.Color) {
	el := nodeOf(b)
	if el == nil || p.t.r == nil {
		return defaultSelectionBG, nil
	}
	if e, ok := p.selCache[el]; ok {
		return e.bg, e.fg
	}
	e := selColors{bg: defaultSelectionBG}
	if ps := p.t.r.PseudoStyle(el, css.PseudoSelection); ps != nil && pseudoMatches(p.t.r, el, css.PseudoSelection) {
		if !ps.BackgroundColor.IsTransparent() {
			e.bg = ps.BackgroundColor
		} else {
			e.bg = css.Color{}
		}
		if es := p.t.r.Style(el); es == nil || ps.Color != es.Color {
			c := ps.Color
			e.fg = &c
		}
	}
	if p.selCache == nil {
		p.selCache = map[*dom.Node]selColors{}
	}
	p.selCache[el] = e
	return e.bg, e.fg
}

type selColors struct {
	bg css.Color
	fg *css.Color
}

func (p *painter) drawRun(fr *frag, origin geom.Point, col css.Color) {
	if len(fr.glyphs) == 0 || col.IsTransparent() {
		return
	}
	text.DrawText(p.c, fr.glyphs, origin, solid(col))
}

// shadowRun draws a blurred text shadow using the canvas shadow with the
// text itself drawn far outside the clip.
func (p *painter) shadowRun(fr *frag, origin geom.Point, s css.Shadow) {
	if len(fr.glyphs) == 0 {
		return
	}
	m := p.c.Transform()
	sc := p.deviceScale()
	cb := p.c.ClipBounds()
	k := (cb.W()+cb.H())/sc + fr.w + 6*s.Blur + 100
	p.c.Save()
	d := m.ApplyVec(geom.Pt(s.OffsetX-k, s.OffsetY))
	p.c.SetShadow(gfx.Shadow{OffsetX: d.X, OffsetY: d.Y, Blur: s.Blur * sc, Color: nrgba(s.Color)})
	text.DrawText(p.c, fr.glyphs, geom.Pt(origin.X+k, origin.Y), solid(css.Color{R: s.Color.R, G: s.Color.G, B: s.Color.B, A: 255}))
	p.c.Restore()
}

func (p *painter) paintDecorations(it *ditem, dx, dy float64, col *css.Color) {
	p.paintDecorationsKind(it, dx, dy, col, css.TextDecorationUnderline|css.TextDecorationOverline|css.TextDecorationLineThrough)
}

// paintDecorationsKind paints the text decorations of a fragment whose
// lines are in mask.
func (p *painter) paintDecorationsKind(it *ditem, dx, dy float64, override *css.Color, mask css.TextDecorationLine) {
	fr := it.fr
	if len(fr.decos) == 0 || fr.w <= 0 {
		return
	}
	f := fr.font
	if f == nil {
		return
	}
	x0 := it.ox + fr.x + dx
	x1 := x0 + fr.w
	base := it.oy + fr.baseline + dy
	for _, d := range fr.decos {
		col := d.color
		if override != nil {
			col = *override
		}
		if col.IsTransparent() {
			continue
		}
		th := d.thickness
		if !(th > 0) {
			th = f.ulThick
			if !(th > 0) {
				th = math.Max(1, f.size/14)
			}
		}
		th = math.Max(th, 1/p.deviceScale())
		lines := d.line & mask
		if lines&css.TextDecorationUnderline != 0 {
			pos := f.ulPos
			if !(pos > 0) {
				pos = f.size * 0.1
			}
			y := base + pos + d.offset
			p.decoLine(x0, x1, y, th, d.style, col)
		}
		if lines&css.TextDecorationOverline != 0 {
			p.decoLine(x0, x1, base-f.ascent+th/2, th, d.style, col)
		}
		if lines&css.TextDecorationLineThrough != 0 {
			pos := f.strikePos
			if !(pos > 0) {
				pos = f.xHeight / 2
				if !(pos > 0) {
					pos = f.size * 0.3
				}
			}
			p.decoLine(x0, x1, base-pos, th, d.style, col)
		}
	}
}

// decoLine draws a horizontal decoration line centered at y.
func (p *painter) decoLine(x0, x1, y, th float64, style css.TextDecorationStyle, col css.Color) {
	if x1 <= x0 {
		return
	}
	paint := solid(col)
	switch style {
	case css.TextDecorationStyleDouble:
		p.c.FillRect(geom.Rect{Min: geom.Pt(x0, y-th/2), Max: geom.Pt(x1, y+th/2)}, paint)
		y2 := y + th*2
		p.c.FillRect(geom.Rect{Min: geom.Pt(x0, y2-th/2), Max: geom.Pt(x1, y2+th/2)}, paint)
	case css.TextDecorationStyleDotted, css.TextDecorationStyleDashed:
		path := gfx.NewPath()
		path.MoveTo(x0, y)
		path.LineTo(x1, y)
		st := gfx.StrokeStyle{Width: th}
		if style == css.TextDecorationStyleDotted {
			st.Dash = []float64{th, th}
		} else {
			st.Dash = []float64{3 * th, 2 * th}
		}
		p.c.Stroke(path, st, paint)
	case css.TextDecorationStyleWavy:
		amp := math.Max(th, 1)
		wl := amp * 4
		path := gfx.NewPath()
		path.MoveTo(x0, y)
		n := 0
		for x := x0; x < x1 && n < 10000; x += wl {
			path.CubicTo(x+wl/4, y-amp*1.3, x+wl/4, y-amp*1.3, x+wl/2, y)
			path.CubicTo(x+3*wl/4, y+amp*1.3, x+3*wl/4, y+amp*1.3, x+wl, y)
			n++
		}
		p.c.Save()
		p.c.ClipRect(geom.Rect{Min: geom.Pt(x0, y-3*amp), Max: geom.Pt(x1, y+3*amp)})
		p.c.Stroke(path, gfx.StrokeStyle{Width: th}, paint)
		p.c.Restore()
	default:
		p.c.FillRect(geom.Rect{Min: geom.Pt(x0, y-th/2), Max: geom.Pt(x1, y+th/2)}, paint)
	}
}

// drawLabel draws a single line of text in style cs with its baseline at
// (x, y), clipped to nothing; returns the advance.
func (p *painter) drawLabel(cs *css.ComputedStyle, s string, x, y float64, col css.Color) float64 {
	if s == "" || p.t.lc == nil {
		return 0
	}
	f := p.t.lc.font(cs)
	if f.face == nil {
		return 0
	}
	g := text.Shape(f.face, f.size, s, p.t.lc.shapeOpts(cs, false))
	text.DrawText(p.c, g, geom.Pt(x, y), solid(col))
	return g.Width()
}

func (p *painter) labelWidth(cs *css.ComputedStyle, s string) float64 {
	if s == "" || p.t.lc == nil {
		return 0
	}
	f := p.t.lc.font(cs)
	if f.face == nil {
		return 0
	}
	return text.Shape(f.face, f.size, s, p.t.lc.shapeOpts(cs, false)).Width()
}
