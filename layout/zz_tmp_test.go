package layout

// Tests for the selection / caret API.

import (
	"testing"

	"browser/dom"
)

func firstText(n *dom.Node) *dom.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == dom.TextNode {
			return c
		}
		if t := firstText(c); t != nil {
			return t
		}
	}
	return nil
}

func TestTextPositionAt(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="font:20px monospace;width:400px">hello   world</div><div id=b style="font:20px monospace">x😀y</div>`, 800, 600)
	a := p.doc.GetElementByID("a")
	tn := firstText(a)
	// monospace 20px: advance ~12px; "hello world" (collapsed)
	cw := p.tr.CaretRect(tn, 1).Min.X - p.tr.CaretRect(tn, 0).Min.X
	if cw < 8 || cw > 16 {
		t.Fatalf("char width %.2f", cw)
	}
	n, off, ok := p.tr.TextPositionAt(cw*2.2, 10)
	if !ok || n != tn || off != 2 {
		t.Errorf("TextPositionAt = %v %d %v, want offset 2", n, off, ok)
	}
	// after the collapsed spaces: "world" starts at DOM offset 8, visual column 6
	n, off, ok = p.tr.TextPositionAt(cw*6.1, 10)
	if !ok || off != 8 {
		t.Errorf("offset after collapsed space = %d, want 8", off)
	}
	// far right of the line: end of text
	n, off, ok = p.tr.TextPositionAt(390, 10)
	if !ok || off != 13 {
		t.Errorf("end offset = %d, want 13", off)
	}
	// below everything: nearest line
	if _, _, ok := p.tr.TextPositionAt(5, 500); !ok {
		t.Error("no position below the content")
	}
	// UTF-16 offsets: astral char counts as 2
	tb := firstText(p.doc.GetElementByID("b"))
	r := p.tr.CaretRect(tb, 3)
	n, off, ok = p.tr.TextPositionAt(r.Min.X+1, r.Min.Y+5)
	if !ok || n != tb || off != 3 {
		t.Errorf("after emoji: %v %d", n, off)
	}
}

func TestRangeRectsAndCaret(t *testing.T) {
	p := layoutHTML(t, reset+`<p id=a style="margin:0;width:200px">one two three four five six seven eight nine ten</p><p id=b style="margin:0">tail <b>bold</b> end</p>`, 800, 600)
	ta := firstText(p.doc.GetElementByID("a"))
	pb := p.doc.GetElementByID("b")
	rs := p.tr.RangeRects(ta, 4, ta, 7) // "two"
	if len(rs) != 1 || rs[0].W() < 10 || rs[0].Min.X < 10 {
		t.Fatalf("rects %v", rs)
	}
	c0 := p.tr.CaretRect(ta, 4)
	if !near(c0.Min.X, rs[0].Min.X) || !near(c0.H(), rs[0].H()) {
		t.Errorf("caret %v vs rect %v", c0, rs[0])
	}
	// multi-line, across elements: from "three" to inside <b>
	bold := firstText(pb.FirstChild.NextSibling)
	rs = p.tr.RangeRects(ta, 8, bold, 2)
	if len(rs) < 3 {
		t.Fatalf("multi-line rects %d", len(rs))
	}
	last := rs[len(rs)-1]
	if last.Min.Y < 20 {
		t.Errorf("last rect not on the second paragraph: %v", last)
	}
	// element boundary points: whole second paragraph
	rs = p.tr.RangeRects(pb, 0, pb, 3)
	if len(rs) < 3 {
		t.Errorf("element-range rects %d, want >= 3", len(rs))
	}
	// inverted range
	if rs := p.tr.RangeRects(ta, 7, ta, 4); len(rs) != 0 {
		t.Errorf("inverted range gave %v", rs)
	}
	// caret at element position resolves into text
	if r := p.tr.CaretRect(pb, 0); r.H() <= 0 {
		t.Errorf("element caret %v", r)
	}
}

func TestSelectionPaint(t *testing.T) {
	p := layoutHTML(t, reset+`<style>#a::selection{background:rgb(0,255,0);color:rgb(255,0,0)}</style><div id=a style="font:20px sans-serif">Selected text</div>`, 300, 100)
	ta := firstText(p.doc.GetElementByID("a"))
	p.tr.Selection = &Selection{StartNode: ta, StartOffset: 0, EndNode: ta, EndOffset: 8}
	img := paintPage(p, 300, 100)
	r := p.tr.RangeRects(ta, 0, ta, 8)[0]
	green := 0
	for x := int(r.Min.X) + 1; x < int(r.Max.X)-1; x++ {
		if c := px(img, x, int(r.Min.Y)+2); c[1] > 200 && c[0] < 50 {
			green++
		}
	}
	if green < int(r.W())/2 {
		t.Errorf("selection background not painted (%d px)", green)
	}
	if c := px(img, int(r.Max.X)+20, int(r.Min.Y)+2); c[1] > 200 && c[0] < 50 {
		t.Error("highlight beyond the selection")
	}
}

func TestScrollInfoFixed(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=f style="position:fixed;top:0;overflow:auto;height:100px;width:200px"><div style="height:1000px"></div></div>
	<div id=a style="position:absolute;top:0;overflow:auto;height:100px;width:200px"><div style="height:1000px"></div></div>`, 800, 600)
	for _, id := range []string{"f", "a"} {
		_, sh, _, ch := p.tr.ScrollInfo(p.doc.GetElementByID(id))
		if !near(sh, 1000) || !near(ch, 100) {
			t.Errorf("#%s ScrollInfo h = %v / %v", id, sh, ch)
		}
	}
	p.tr.SetScroll(p.doc.GetElementByID("f"), 0, 300)
	if _, y := p.tr.ScrollPosition(p.doc.GetElementByID("f")); !near(y, 300) {
		t.Errorf("fixed scroll offset %v", y)
	}
}

func TestAbsposGridArea(t *testing.T) {
	p := layoutHTML(t, reset+`<div style="position:relative;display:grid;grid-template-columns:100px 200px 50px;grid-template-rows:40px 60px;gap:10px;padding:5px;width:380px">
	<div></div>
	<div id=a style="position:absolute;grid-column:2/4;grid-row:2/3;top:0;left:0;right:0;bottom:0"></div>
	<div id=b style="position:absolute;grid-column:2;top:0;bottom:0;left:0;width:10px"></div>
	<div id=c style="position:absolute;inset:0"></div>
	</div>`, 800, 600)
	p.expect("a", 5+110, 5+50, 260, 60)
	p.expect("b", 5+110, 0, 10, 120) // rows auto: padding box height (5+40+10+60+5)
	p.expect("c", 0, 0, 390, 120)
}

func TestTablePercentHeights(t *testing.T) {
	p := layoutHTML(t, reset+`<table style="height:300px;border-spacing:0"><tr id=r1 style="height:20%"><td>a</td></tr><tr id=r2><td>b</td></tr></table>
	<table style="height:200px;border-spacing:0"><tr><td id=c style="height:75%;padding:0">c</td></tr><tr><td>d</td></tr></table>`, 800, 600)
	r1 := p.box("r1")
	if !near(r1.H(), 60) {
		t.Errorf("20%% row height = %.1f, want 60", r1.H())
	}
	c := p.box("c")
	if !near(c.H(), 150) {
		t.Errorf("75%% cell height = %.1f, want 150", c.H())
	}
}

func TestClassicScrollbarGutters(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=s style="overflow:scroll;width:200px;height:100px"><div id=sc>x</div></div>
	<div id=a style="overflow:auto;width:200px;height:100px"><div id=ac style="height:300px"></div></div>
	<div id=a2 style="overflow:auto;width:200px;height:100px"><div id=a2c style="height:30px"></div></div>
	<div id=n style="overflow:scroll;scrollbar-width:none;width:200px;height:100px"><div id=nc>x</div></div>
	<div id=th style="overflow-y:scroll;scrollbar-width:thin;width:200px;height:100px"><div id=thc>x</div></div>
	<div id=bb style="overflow:scroll;box-sizing:border-box;width:200px;height:100px"><div id=bbc>x</div></div>`, 800, 600)
	cases := []struct {
		box, child string
		w, cw      float64
	}{{"s", "sc", 200, 185}, {"a", "ac", 200, 185}, {"a2", "a2c", 200, 200}, {"n", "nc", 200, 200}, {"th", "thc", 200, 189}, {"bb", "bbc", 200, 185}}
	for _, c := range cases {
		if b := p.box(c.box); !near(b.W(), c.w) {
			t.Errorf("#%s width = %.1f, want %.1f", c.box, b.W(), c.w)
		}
		if b := p.box(c.child); !near(b.W(), c.cw) {
			t.Errorf("#%s width = %.1f, want %.1f", c.child, b.W(), c.cw)
		}
	}
	s := p.doc.GetElementByID("s")
	if _, _, cw, ch := p.tr.ScrollInfo(s); !near(cw, 185) || !near(ch, 85) {
		t.Errorf("ScrollInfo client = %v x %v", cw, ch)
	}
	if b := p.box("s"); !near(b.H(), 100) {
		t.Errorf("#s height = %.1f, want 100", b.H())
	}
}
