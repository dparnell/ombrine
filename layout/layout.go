// Package layout implements the CSS box model: box tree generation, block,
// inline, float and positioned layout, flex/grid/table (via the layout/flex,
// layout/grid and layout/table packages), replaced elements, form controls,
// a display list with CSS 2.1 Appendix E painting order, scrolling and
// geometry queries (hit testing, client rects, offsets).
package layout

import (
	"fmt"
	"math"
	"runtime/debug"

	"browser/css"
	"browser/dom"
	"browser/gfx/text"
	"browser/resource"
	"browser/style"
)

// Viewport is the initial containing block size in CSS px and the device
// pixel ratio.
type Viewport struct {
	W, H float64
	DPR  float64
}

// Tree is the result of laying out a document.
type Tree struct {
	Root *Box
	doc  *dom.Document
	r    *style.Resolver
	res  resource.Provider
	vp   Viewport

	boxOf map[*dom.Node]*Box // principal box per node

	dl      *displayList
	scrollX float64 // viewport scroll
	scrollY float64
	docW    float64
	docH    float64

	lc       *lctx // fonts for painting
	paintGen int
	err      error // internal error recovered during layout/paint (for tests)
}

// lctx carries per-layout state.
type lctx struct {
	t         *Tree
	r         *style.Resolver
	res       resource.Provider
	fonts     *text.FontDB
	vp        Viewport
	fontLocal map[fontKey]*fontInfo
	gen       int
	absq      map[*Box][]*Box // containing block → pending abspos boxes
	fixedq    []*Box
	icb       *Box // root box (initial containing block owner)
	depth     int
	work      int // box layouts performed (bounded by workBudget)
	budget    int
}

// overBudget reports whether layout has done so much work that it must
// switch to approximations (memoized results) to guarantee termination.
func (l *lctx) overBudget() bool { return l.work > l.budget }

const maxLayoutDepth = 900

// Layout lays out doc for the viewport vp. It never panics: on an internal
// error it returns a tree with whatever was laid out (possibly empty).
func Layout(doc *dom.Document, r *style.Resolver, res resource.Provider, vp Viewport) (t *Tree) {
	if res == nil {
		res = resource.Null{}
	}
	vp.W = clampVP(vp.W, 800)
	vp.H = clampVP(vp.H, 600)
	if !(vp.DPR > 0) || vp.DPR > 16 {
		vp.DPR = 1
	}
	t = &Tree{doc: doc, r: r, res: res, vp: vp, boxOf: map[*dom.Node]*Box{}}
	if doc == nil || r == nil {
		return t
	}
	defer func() {
		if e := recover(); e != nil {
			// never propagate a panic from layout; keep a usable tree
			t.err = fmt.Errorf("layout panic: %v\n%s", e, debug.Stack())
			t.dl = nil
			if t.Root != nil {
				func() {
					defer func() { _ = recover() }()
					t.buildDisplayList()
				}()
			}
		}
	}()
	bd := &builder{t: t, r: r}
	root := bd.buildTree(doc)
	t.Root = root
	if root == nil {
		t.docW, t.docH = vp.W, vp.H
		return t
	}
	t.indexBoxes()
	l := &lctx{t: t, r: r, res: res, fonts: res.Fonts(), vp: vp, fontLocal: map[fontKey]*fontInfo{}, gen: 1, absq: map[*Box][]*Box{}, icb: root}
	l.budget = 64*bd.nboxes + 100000
	if l.fonts == nil {
		l.fonts = resource.Null{}.Fonts()
	}
	t.lc = l
	l.layoutRoot(root)
	t.computeOverflow()
	t.buildDisplayList()
	return t
}

func clampVP(v, def float64) float64 {
	if !(v > 0) || math.IsInf(v, 0) {
		return def
	}
	if v > 1e6 {
		return 1e6
	}
	return v
}

// indexBoxes records the principal box of every node (first box in tree
// order that is not a pseudo-element box).
func (t *Tree) indexBoxes() {
	walkBoxes(t.Root, func(b *Box) bool {
		if b.Node != nil && b.pseudo == css.PseudoNone {
			if _, ok := t.boxOf[b.Node]; !ok {
				t.boxOf[b.Node] = b
			}
		}
		return true
	})
}

// walkBoxes visits b and its descendants in pre-order (iteratively).
// fn returns false to skip a box's children. Outside markers are visited
// after their list item.
func walkBoxes(b *Box, fn func(*Box) bool) {
	if b == nil {
		return
	}
	stack := []*Box{b}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !fn(x) {
			continue
		}
		for i := len(x.Kids) - 1; i >= 0; i-- {
			stack = append(stack, x.Kids[i])
		}
		if x.marker != nil {
			stack = append(stack, x.marker)
		}
	}
}

// layoutRoot lays out the root element box against the initial containing
// block.
func (l *lctx) layoutRoot(root *Box) {
	cbW, cbH := l.vp.W, l.vp.H
	l.resolveEdges(root, cbW)
	root.W = l.blockWidth(root, cbW, cbW)
	f := &bfc{}
	res := l.layoutInside(root, f, 0, 0, cbH, -1)
	root.X = root.margin.Left
	root.Y = root.margin.Top
	_ = res
	// the root's margins do not collapse with anything
	l.layoutAbsFor(nil) // initial containing block
}

// DocumentSize returns the scrollable size of the document (at least the
// viewport size).
func (t *Tree) DocumentSize() (w, h float64) {
	if t == nil {
		return 0, 0
	}
	return t.docW, t.docH
}

// Viewport returns the viewport used for layout.
func (t *Tree) Viewport() Viewport { return t.vp }

// BoxOf returns the principal box of node n (nil if it generates none).
func (t *Tree) BoxOf(n *dom.Node) *Box {
	if t == nil {
		return nil
	}
	return t.boxOf[n]
}
