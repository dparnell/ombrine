package layout

import "testing"

func TestEllipsis(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="width:100px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">This line is far too long to fit</div>`, 800, 600)
	b := p.tr.BoxOf(p.doc.GetElementByID("a"))
	if len(b.lines) != 1 {
		t.Fatalf("%d lines", len(b.lines))
	}
	frs := b.lines[0].frags
	last := frs[len(frs)-1]
	if last.gen != "\u2026" || last.x+last.w > 100.5 {
		t.Errorf("no ellipsis at the end: %+v", last)
	}
	found := false
	for _, it := range p.tr.dl.items {
		if it.kind == dText && it.fr == last {
			found = true
		}
	}
	if !found {
		t.Error("ellipsis fragment not in the display list")
	}
}

func TestBackgroundPositionRight(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="background: url(x.png) no-repeat; background-position: right"></div>`, 800, 600)
	b := p.tr.BoxOf(p.doc.GetElementByID("a"))
	if len(b.Style.BackgroundPositionX) != 1 || posOffset(b.Style.BackgroundPositionX[0], 30) != 30 {
		t.Errorf("background-position right: %#v", b.Style.BackgroundPositionX)
	}
}

func TestScrollContainerHitAndRects(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=s style="overflow:auto;width:200px;height:100px"><div style="height:150px"></div><div id=in style="height:30px"></div><div style="height:200px"></div></div>
<div id=fx style="position:fixed;top:0;left:300px;width:10px;height:10px"></div><div style="height:2000px"></div>`, 800, 600)
	s := p.doc.GetElementByID("s")
	in := p.doc.GetElementByID("in")
	p.tr.SetScroll(s, 0, 120)
	r, _ := p.tr.BorderBox(in)
	if !near(r.Min.Y, 30) {
		t.Errorf("scrolled child at y=%.1f, want 30", r.Min.Y)
	}
	if n, _ := p.tr.HitTest(10, 40); n != in {
		t.Errorf("hit in scrolled container = %v", n)
	}
	if n, _ := p.tr.HitTest(10, 5); n == in {
		t.Error("hit outside the scrolled child")
	}
	// viewport scroll: fixed boxes move with the viewport in document coords
	p.tr.SetScroll(nil, 0, 500)
	if r := p.box("fx"); !near(r.Min.Y, 500) {
		t.Errorf("fixed box at doc y=%.1f, want 500", r.Min.Y)
	}
	if n, _ := p.tr.HitTest(305, 505); n != p.doc.GetElementByID("fx") {
		t.Errorf("hit fixed after scroll = %v", n)
	}
}

func TestTransformedHitTest(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="margin:100px;width:100px;height:20px;transform:rotate(90deg)"></div>`, 800, 600)
	// rotated about its center (150,110): now spans x 140..160, y 60..160
	if n, _ := p.tr.HitTest(150, 70); n != p.doc.GetElementByID("a") {
		t.Errorf("hit rotated = %v", n)
	}
	if n, _ := p.tr.HitTest(110, 110); n == p.doc.GetElementByID("a") {
		t.Error("hit outside rotated box")
	}
}

func TestBottomMarginCollapse(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=p><div style="height:10px;margin-bottom:30px"></div></div><div id=n style="margin-top:20px;height:5px"></div>
<div id=q style="min-height:20px"><div style="height:10px;margin-bottom:30px"></div></div><div id=m style="height:5px"></div>`, 800, 600)
	p.expect("p", 0, 0, 800, 10) // child's bottom margin collapses through p
	p.expectY("n", 40)           // max(30, 20)
	p.expectY("q", 45)
	p.expectY("m", 85) // min-height: the child margin stays inside q (45 + 10 + 30)
}
