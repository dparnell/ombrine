package table

import (
	"math"
	"sync"

	"browser/css"
	"browser/layout/fc"
)

// Limits protecting against hostile markup.
const (
	maxCols     = 20000   // hard cap on the number of grid columns
	maxSlots    = 4 << 20 // cap on rows*cols
	maxSegments = 1 << 20 // cap on emitted collapsed border segments
)

var (
	defStyleOnce sync.Once
	defStyle     *css.ComputedStyle
)

func defaultStyle() *css.ComputedStyle {
	defStyleOnce.Do(func() { defStyle = css.InitialStyle() })
	return defStyle
}

// vertical alignment classes of cells
const (
	vaBaseline = iota
	vaTop
	vaMiddle
	vaBottom
)

type cellRec struct {
	cell   Cell
	cs     *css.ComputedStyle
	row    int // visual row index
	col    int // logical start column
	rspan  int
	cspan  int
	valign int

	border fc.Edges // used border widths (collapsed halves or style borders)

	// intrinsic constraints (cached per call)
	measured   bool
	minW, maxW float64
	fixed      bool    // specified px width
	pct        float64 // percentage width (0 = none)

	// heights
	natH, base float64
	bpTop, bpV float64
	w          float64 // used border-box width
}

type rowRec struct {
	box   Positioner
	style *css.ComputedStyle
	group int // visual group index
}

type groupRec struct {
	box        Positioner
	style      *css.ComputedStyle
	start, end int // visual row range [start, end)
}

type grid struct {
	t        *Table
	cs       *css.ComputedStyle
	rows     []rowRec
	groups   []groupRec
	cells    []cellRec
	dropped  []Cell
	ncols    int
	rtl      bool
	collapse bool
	hs, vs   float64

	// visibility: collapse
	rowColl, colColl   []bool // nil when nothing is collapsed
	nVisRows, nVisCols int

	// collapsed model
	owner []int32  // nrows*ncols, logical columns; -1 = empty
	bp    fc.Edges // table border+padding (collapse: half outer borders)
}

func nonNeg(v float64) float64 {
	v = fc.Clamp(v)
	if v < 0 {
		return 0
	}
	return v
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// build constructs the grid from the table structure using the HTML table
// model's slot assignment.
func build(t *Table) *grid {
	g := &grid{t: t, cs: t.Style}
	if g.cs == nil {
		g.cs = defaultStyle()
	}
	g.rtl = g.cs.Direction == css.DirectionRtl
	g.collapse = g.cs.BorderCollapse == css.BorderCollapseCollapse
	if !g.collapse {
		g.hs = nonNeg(g.cs.BorderSpacing.H)
		g.vs = nonNeg(g.cs.BorderSpacing.V)
	}

	// Visual group order: first header, bodies, first footer.
	head, foot := -1, -1
	for i := range t.Groups {
		switch t.Groups[i].Kind {
		case Header:
			if head < 0 {
				head = i
			}
		case Footer:
			if foot < 0 {
				foot = i
			}
		}
	}
	order := make([]int, 0, len(t.Groups))
	if head >= 0 {
		order = append(order, head)
	}
	for i := range t.Groups {
		if i != head && i != foot {
			order = append(order, i)
		}
	}
	if foot >= 0 {
		order = append(order, foot)
	}

	nrows := 0
	for _, gi := range order {
		nrows += len(t.Groups[gi].Rows)
	}
	g.rows = make([]rowRec, 0, nrows)
	g.groups = make([]groupRec, 0, len(order))

	colCap := maxCols
	if nrows > 0 && maxSlots/nrows < colCap {
		colCap = maxSlots / nrows
		if colCap < 1 {
			colCap = 1
		}
	}
	downTo := make([]int, 0, 16) // per column: last visual row occupied
	ncells := 0
	for _, gi := range order {
		for ri := range t.Groups[gi].Rows {
			ncells += len(t.Groups[gi].Rows[ri].Cells)
		}
	}
	g.cells = make([]cellRec, 0, ncells)

	ncols := 0
	for _, gi := range order {
		grp := &t.Groups[gi]
		start := len(g.rows)
		end := start + len(grp.Rows)
		gidx := len(g.groups)
		g.groups = append(g.groups, groupRec{box: grp.Box, style: grp.Style, start: start, end: end})
		for ri := range grp.Rows {
			row := &grp.Rows[ri]
			r := len(g.rows)
			g.rows = append(g.rows, rowRec{box: row.Box, style: row.Style, group: gidx})
			cur := 0
			for _, sl := range row.Cells {
				if sl.Cell == nil {
					continue
				}
				for cur < len(downTo) && downTo[cur] >= r {
					cur++
				}
				if cur >= colCap {
					g.dropped = append(g.dropped, sl.Cell)
					continue
				}
				cspan := sl.ColSpan
				if cspan < 1 {
					cspan = 1
				}
				if cspan > colCap-cur {
					cspan = colCap - cur
				}
				// Overlap with cells spanning down from above: clip the
				// colspan at the first occupied slot so cells never overlap.
				for k := 1; k < cspan; k++ {
					if cur+k < len(downTo) && downTo[cur+k] >= r {
						cspan = k
						break
					}
				}
				rspan := sl.RowSpan
				if rspan <= 0 || rspan > end-r {
					rspan = end - r
				}
				for len(downTo) < cur+cspan {
					downTo = append(downTo, -1)
				}
				for k := cur; k < cur+cspan; k++ {
					downTo[k] = r + rspan - 1
				}
				cs := sl.Cell.Style()
				if cs == nil {
					cs = defaultStyle()
				}
				g.cells = append(g.cells, cellRec{cell: sl.Cell, cs: cs, row: r, col: cur, rspan: rspan, cspan: cspan, valign: valignOf(cs)})
				cur += cspan
			}
		}
	}
	ncols = len(downTo)
	if len(t.Columns) > ncols {
		ncols = len(t.Columns)
	}
	if ncols > colCap {
		ncols = colCap
	}
	g.ncols = ncols

	collapsed := func(s *css.ComputedStyle) bool { return s != nil && s.Visibility == css.VisibilityCollapse }
	g.nVisRows = len(g.rows)
	for r := range g.rows {
		if collapsed(g.rows[r].style) || collapsed(g.groups[g.rows[r].group].style) {
			if g.rowColl == nil {
				g.rowColl = make([]bool, len(g.rows))
			}
			g.rowColl[r] = true
			g.nVisRows--
		}
	}
	g.nVisCols = ncols
	for c := 0; c < ncols && c < len(t.Columns); c++ {
		if collapsed(t.Columns[c].Style) || collapsed(t.Columns[c].GroupStyle) {
			if g.colColl == nil {
				g.colColl = make([]bool, ncols)
			}
			g.colColl[c] = true
			g.nVisCols--
		}
	}
	return g
}

func (g *grid) rowCollapsed(r int) bool { return g.rowColl != nil && g.rowColl[r] }
func (g *grid) colCollapsed(c int) bool { return g.colColl != nil && g.colColl[c] }

func valignOf(cs *css.ComputedStyle) int {
	switch cs.VerticalAlign.Keyword {
	case css.VerticalAlignKeywordTop:
		return vaTop
	case css.VerticalAlignKeywordMiddle:
		return vaMiddle
	case css.VerticalAlignKeywordBottom:
		return vaBottom
	}
	return vaBaseline
}

// colStyle returns the style providing a column's width (the col, or the
// colgroup when the column has no col element).
func (g *grid) colWidthStyle(c int) *css.ComputedStyle {
	if c < 0 || c >= len(g.t.Columns) {
		return nil
	}
	if s := g.t.Columns[c].Style; s != nil {
		return s
	}
	return g.t.Columns[c].GroupStyle
}

// lc maps a visual column index to a logical one.
func (g *grid) lc(vc int) int {
	if g.rtl {
		return g.ncols - 1 - vc
	}
	return vc
}

// spanW is the border-box width of a cell spanning columns [c, c+n):
// the column widths plus the spacing between the visible ones.
func (g *grid) spanW(colW []float64, c, n int) float64 {
	w, vis := 0.0, 0
	for k := c; k < c+n && k < len(colW); k++ {
		w += colW[k]
		if !g.colCollapsed(k) {
			vis++
		}
	}
	if vis > 1 {
		w += float64(vis-1) * g.hs
	}
	return w
}

// spanH is the border-box height of a cell spanning rows [r, r+n).
func (g *grid) spanH(rowH []float64, r, n int) float64 {
	h, vis := 0.0, 0
	for k := r; k < r+n && k < len(rowH); k++ {
		h += rowH[k]
		if !g.rowCollapsed(k) {
			vis++
		}
	}
	if vis > 1 {
		h += float64(vis-1) * g.vs
	}
	return h
}

// spacingH is the total horizontal border-spacing.
func (g *grid) spacingH() float64 {
	if g.nVisCols <= 0 {
		return 0
	}
	return float64(g.nVisCols+1) * g.hs
}

func (g *grid) spacingV() float64 {
	if g.nVisRows <= 0 {
		return 0
	}
	return float64(g.nVisRows+1) * g.vs
}
