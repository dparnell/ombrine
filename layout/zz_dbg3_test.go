package layout

// Tests for multi-column layout and vertical writing modes.

import "testing"

func TestMulticolBlocks(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=m style="column-count:3;column-gap:30px;width:330px">
	<div id=a style="height:50px"></div><div id=b style="height:50px"></div><div id=c style="height:50px"></div>
	<div id=d style="height:50px"></div><div id=e style="height:50px"></div><div id=f style="height:50px"></div></div>
	<div id=after style="height:10px"></div>`, 800, 600)
	// column width (330 - 2*30) / 3 = 90; six 50px blocks balance to two per column
	p.expect("a", 0, 0, 90, 50)
	p.expect("b", 0, 50, 90, 50)
	p.expect("c", 120, 0, 90, 50)
	p.expect("e", 240, 0, 90, 50)
	p.expect("f", 240, 50, 90, 50)
	p.expect("m", 0, 0, 330, 100)
	p.expectY("after", 100)
}

func TestMulticolWidthAndSpanner(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=m style="columns:100px;column-gap:10px;width:430px">
	<div id=a style="height:40px"></div><div id=b style="height:40px"></div>
	<h2 id=s style="column-span:all;height:20px;margin:0"></h2>
	<div id=c style="height:40px"></div></div>`, 800, 600)
	// floor((430+10)/(100+10)) = 4 columns of 100px
	p.expect("a", 0, 0, 100, 40)
	p.expect("b", 110, 0, 100, 40)
	p.expect("s", 0, 40, 430, 20)
	p.expect("c", 0, 60, 100, 40)
	p.expect("m", 0, 0, 430, 100)
}

func TestMulticolLinesAndFill(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=m style="column-count:2;column-gap:0;width:200px;font:10px/10px monospace">
	<span id=t>a<br>b<br>c<br>d</span></div>
	<div id=f style="column-count:2;column-gap:0;width:200px;height:30px;column-fill:auto;font:10px/10px monospace">1<br>2<br>3<br>4</div>`, 800, 600)
	if h := p.box("m").H(); !near(h, 20) {
		t.Errorf("balanced height = %v, want 20", h)
	}
	rs := p.tr.ClientRects(p.doc.GetElementByID("t"))
	if len(rs) < 2 || !near(rs[len(rs)-1].Min.X, 100) {
		t.Errorf("last line should be in the second column: %v", rs)
	}
	if h := p.box("f").H(); !near(h, 30) {
		t.Errorf("column-fill:auto height = %v", h)
	}
}

func TestVerticalRL(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=v style="writing-mode:vertical-rl;height:200px;border:1px solid">
	<div id=a style="width:30px;margin-right:5px"></div><div id=b style="width:20px;height:50px"></div></div>
	<div id=lr style="writing-mode:vertical-lr;height:100px"><div id=c style="width:30px"></div><div id=d style="width:20px"></div></div>`, 800, 600)
	// physical width = sum of the children's block sizes (30 + 5 + 20)
	p.expect("v", 0, 0, 57, 202)
	p.expect("a", 1+20, 1, 30, 200) // first block at the right, after its block-start (right) margin
	p.expect("b", 1, 1, 20, 50)     // second block at the left; physical height 50 = logical width
	if n, _ := p.tr.HitTest(10, 20); n != p.doc.GetElementByID("b") {
		t.Errorf("hit at (10,20) = %v, want #b", n)
	}
	p.expect("lr", 0, 202, 50, 100)
	p.expect("c", 0, 202, 30, 100) // vertical-lr: first block at the left
	p.expect("d", 30, 202, 20, 100)
}
