package table

import (
	"math"

	"browser/css"
	"browser/layout/fc"
)

// side indexes
const (
	sTop = iota
	sRight
	sBottom
	sLeft
)

// bside is one border candidate / resolved collapsed border.
type bside struct {
	w     float64
	style css.BorderStyle
	color css.Color
}

func (b bside) visible() bool {
	return b.w > 0 && b.style != css.BorderStyleNone && b.style != css.BorderStyleHidden
}

// width is the used width of a resolved border (0 when not visible).
func (b bside) width() float64 {
	if !b.visible() {
		return 0
	}
	return b.w
}

func sideOf(cs *css.ComputedStyle, s int) bside {
	if cs == nil {
		return bside{}
	}
	var b bside
	switch s {
	case sTop:
		b = bside{cs.BorderTopWidth, cs.BorderTopStyle, cs.BorderTopColor}
	case sRight:
		b = bside{cs.BorderRightWidth, cs.BorderRightStyle, cs.BorderRightColor}
	case sBottom:
		b = bside{cs.BorderBottomWidth, cs.BorderBottomStyle, cs.BorderBottomColor}
	default:
		b = bside{cs.BorderLeftWidth, cs.BorderLeftStyle, cs.BorderLeftColor}
	}
	b.w = nonNeg(b.w)
	if b.style == css.BorderStyleNone || b.style == css.BorderStyleHidden {
		b.w = 0
	}
	return b
}

// styleRank orders border styles for conflict resolution (§17.6.2.1).
func styleRank(s css.BorderStyle) int {
	switch s {
	case css.BorderStyleDouble:
		return 8
	case css.BorderStyleSolid, css.BorderStyleAuto:
		return 7
	case css.BorderStyleDashed:
		return 6
	case css.BorderStyleDotted:
		return 5
	case css.BorderStyleRidge:
		return 4
	case css.BorderStyleOutset:
		return 3
	case css.BorderStyleGroove:
		return 2
	case css.BorderStyleInset:
		return 1
	}
	return 0
}

// resolver accumulates candidates in priority order (cell, row, row group,
// column, column group, table; left/top-most first). Later candidates win
// only when strictly better.
type resolver struct {
	best   bside
	set    bool
	hidden bool
}

func (r *resolver) add(b bside) {
	if r.hidden {
		return
	}
	if b.style == css.BorderStyleHidden {
		r.hidden = true
		r.best = bside{style: css.BorderStyleHidden}
		return
	}
	if !r.set {
		r.best, r.set = b, true
		return
	}
	if b.w > r.best.w || (b.w == r.best.w && styleRank(b.style) > styleRank(r.best.style)) {
		r.best = b
	}
}

func (r *resolver) addCS(cs *css.ComputedStyle, s int) {
	if cs != nil {
		r.add(sideOf(cs, s))
	}
}

func (g *grid) ownerAt(r, vc int) int32 {
	if r < 0 || r >= len(g.rows) || vc < 0 || vc >= g.ncols {
		return -1
	}
	return g.owner[r*g.ncols+g.lc(vc)]
}

func (g *grid) column(vc int) (col, group *css.ComputedStyle) {
	c := g.lc(vc)
	if c < 0 || c >= len(g.t.Columns) || vc < 0 || vc >= g.ncols {
		return nil, nil
	}
	return g.t.Columns[c].Style, g.t.Columns[c].GroupStyle
}

// hLine resolves the horizontal collapsed border on grid line r (0..nrows)
// over visual column vc.
func (g *grid) hLine(r, vc int) bside {
	nrows := len(g.rows)
	a, b := g.ownerAt(r-1, vc), g.ownerAt(r, vc)
	if a >= 0 && a == b {
		return bside{}
	}
	var res resolver
	if a >= 0 {
		res.addCS(g.cells[a].cs, sBottom)
	}
	if b >= 0 {
		res.addCS(g.cells[b].cs, sTop)
	}
	if r > 0 {
		res.addCS(g.rows[r-1].style, sBottom)
	}
	if r < nrows {
		res.addCS(g.rows[r].style, sTop)
	}
	if r > 0 {
		if gr := &g.groups[g.rows[r-1].group]; gr.end == r {
			res.addCS(gr.style, sBottom)
		}
	}
	if r < nrows {
		if gr := &g.groups[g.rows[r].group]; gr.start == r {
			res.addCS(gr.style, sTop)
		}
	}
	if r == 0 || r == nrows {
		s := sTop
		if r == nrows {
			s = sBottom
		}
		col, cg := g.column(vc)
		res.addCS(col, s)
		res.addCS(cg, s)
		res.addCS(g.cs, s)
	}
	return res.best
}

// vLine resolves the vertical collapsed border on visual grid line vc
// (0..ncols) over visual row r.
func (g *grid) vLine(vc, r int) bside {
	n := g.ncols
	a, b := g.ownerAt(r, vc-1), g.ownerAt(r, vc)
	if a >= 0 && a == b {
		return bside{}
	}
	var res resolver
	// Same-type ties go to the left-most (ltr) or right-most (rtl).
	pair := func(left *css.ComputedStyle, right *css.ComputedStyle) {
		if g.rtl {
			res.addCS(right, sLeft)
			res.addCS(left, sRight)
		} else {
			res.addCS(left, sRight)
			res.addCS(right, sLeft)
		}
	}
	var ca, cb *css.ComputedStyle
	if a >= 0 {
		ca = g.cells[a].cs
	}
	if b >= 0 {
		cb = g.cells[b].cs
	}
	pair(ca, cb)
	if vc == 0 || vc == n {
		s := sLeft
		if vc == n {
			s = sRight
		}
		res.addCS(g.rows[r].style, s)
		res.addCS(g.groups[g.rows[r].group].style, s)
	}
	colL, grpL := g.column(vc - 1)
	colR, grpR := g.column(vc)
	pair(colL, colR)
	if grpL != grpR {
		pair(grpL, grpR)
	}
	if vc == 0 {
		res.addCS(g.cs, sLeft)
	}
	if vc == n {
		res.addCS(g.cs, sRight)
	}
	return res.best
}

// setupBorders computes the table's border+padding and, in the collapsing
// model, resolves collapsed borders and assigns cell half-widths.
func (g *grid) setupBorders(cbW float64) {
	if !g.collapse {
		g.bp = fc.BorderPadding(g.cs, cbW)
		for i := range g.cells {
			g.cells[i].border = fc.Border(g.cells[i].cs)
		}
		return
	}
	nrows, n := len(g.rows), g.ncols
	if nrows == 0 || n == 0 {
		for s := 0; s < 4; s++ {
			setEdge(&g.bp, s, sideOf(g.cs, s).width()/2)
		}
		for i := range g.cells {
			g.cells[i].cell.SetCollapsedBorder(fc.Edges{})
		}
		return
	}
	g.owner = make([]int32, nrows*n)
	for i := range g.owner {
		g.owner[i] = -1
	}
	for i := range g.cells {
		c := &g.cells[i]
		for r := c.row; r < c.row+c.rspan; r++ {
			base := r * n
			for k := c.col; k < c.col+c.cspan; k++ {
				if g.owner[base+k] < 0 {
					g.owner[base+k] = int32(i)
				}
			}
		}
	}
	edges := make([]fc.Edges, len(g.cells))
	var top, bottom float64
	for r := 0; r <= nrows; r++ {
		for vc := 0; vc < n; vc++ {
			w := g.hLine(r, vc).width() / 2
			if a := g.ownerAt(r-1, vc); a >= 0 {
				edges[a].Bottom = math.Max(edges[a].Bottom, w)
			}
			if b := g.ownerAt(r, vc); b >= 0 {
				edges[b].Top = math.Max(edges[b].Top, w)
			}
			if r == 0 {
				top = math.Max(top, w)
			}
			if r == nrows {
				bottom = math.Max(bottom, w)
			}
		}
	}
	for r := 0; r < nrows; r++ {
		for vc := 0; vc <= n; vc++ {
			w := g.vLine(vc, r).width() / 2
			if a := g.ownerAt(r, vc-1); a >= 0 {
				edges[a].Right = math.Max(edges[a].Right, w)
			}
			if b := g.ownerAt(r, vc); b >= 0 {
				edges[b].Left = math.Max(edges[b].Left, w)
			}
		}
	}
	g.bp = fc.Edges{Top: top, Bottom: bottom, Left: g.vLine(0, 0).width() / 2, Right: g.vLine(n, 0).width() / 2}
	for i := range g.cells {
		g.cells[i].border = edges[i]
		g.cells[i].cell.SetCollapsedBorder(edges[i])
	}
}

func setEdge(e *fc.Edges, s int, v float64) {
	switch s {
	case sTop:
		e.Top = v
	case sRight:
		e.Right = v
	case sBottom:
		e.Bottom = v
	default:
		e.Left = v
	}
}

// segments produces the collapsed border segments. lineX are the visual
// vertical grid line positions (ncols+1), lineY the horizontal ones
// (nrows+1); W/H the grid box border-box size.
func (g *grid) segments(lineX, lineY []float64, W, H float64) []BorderSegment {
	nrows, n := len(g.rows), g.ncols
	var out []BorderSegment
	if nrows == 0 || n == 0 {
		t, r, b, l := sideOf(g.cs, sTop), sideOf(g.cs, sRight), sideOf(g.cs, sBottom), sideOf(g.cs, sLeft)
		if l.visible() {
			out = append(out, BorderSegment{g.bp.Left, 0, g.bp.Left, H, l.w, l.style, l.color})
		}
		if r.visible() {
			out = append(out, BorderSegment{W - g.bp.Right, 0, W - g.bp.Right, H, r.w, r.style, r.color})
		}
		if t.visible() {
			out = append(out, BorderSegment{0, g.bp.Top, W, g.bp.Top, t.w, t.style, t.color})
		}
		if b.visible() {
			out = append(out, BorderSegment{0, H - g.bp.Bottom, W, H - g.bp.Bottom, b.w, b.style, b.color})
		}
		return out
	}
	emit := func(s BorderSegment) {
		if len(out) < maxSegments {
			out = append(out, s)
		}
	}
	// vertical segments
	for vc := 0; vc <= n && len(out) < maxSegments; vc++ {
		x := lineX[vc]
		var cur bside
		start := -1
		flush := func(end int) {
			if start >= 0 {
				emit(BorderSegment{x, lineY[start], x, lineY[end], cur.w, cur.style, cur.color})
			}
			start = -1
		}
		for r := 0; r < nrows; r++ {
			b := g.vLine(vc, r)
			if !b.visible() {
				flush(r)
				continue
			}
			if start >= 0 && b == cur {
				continue
			}
			flush(r)
			cur, start = b, r
		}
		flush(nrows)
	}
	// horizontal segments; extended at the table's outer edges so the outer
	// corners are covered.
	for r := 0; r <= nrows && len(out) < maxSegments; r++ {
		y := lineY[r]
		edgeExt := func(vc int) float64 {
			w := 0.0
			if r > 0 {
				w = g.vLine(vc, r-1).width()
			}
			if r < nrows {
				w = math.Max(w, g.vLine(vc, r).width())
			}
			return w / 2
		}
		var cur bside
		start := -1
		flush := func(end int) {
			if start >= 0 {
				x0, x1 := lineX[start], lineX[end]
				if start == 0 {
					x0 -= edgeExt(0)
				}
				if end == n {
					x1 += edgeExt(n)
				}
				emit(BorderSegment{x0, y, x1, y, cur.w, cur.style, cur.color})
			}
			start = -1
		}
		for vc := 0; vc < n; vc++ {
			b := g.hLine(r, vc)
			if !b.visible() {
				flush(vc)
				continue
			}
			if start >= 0 && b == cur {
				continue
			}
			flush(vc)
			cur, start = b, vc
		}
		flush(n)
	}
	return out
}
