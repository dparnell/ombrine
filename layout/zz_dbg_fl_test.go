package layout

// Tests for CSS masking (mask-image, clip-path) and ::first-letter /
// ::first-line.

import (
	"image"
	"testing"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/html"
	"browser/internal/geom"
	"browser/resource"
	"browser/style"
)

// paintPage paints p's tree into a w×h image.
func paintPage(p *page, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	p.tr.Paint(gfx.NewCanvas(img), geom.RectXYWH(0, 0, float64(w), float64(h)))
	if p.tr.err != nil {
		p.t.Errorf("paint: %v", p.tr.err)
	}
	return img
}

func px(img *image.RGBA, x, y int) [4]uint8 {
	i := img.PixOffset(x, y)
	return [4]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}
}

func TestMaskGradient(t *testing.T) {
	p := layoutHTML(t, reset+`<div style="width:100px;height:40px;background:red;mask-image:linear-gradient(to right, black 50%, transparent 50%)"></div>`, 200, 100)
	img := paintPage(p, 200, 100)
	if c := px(img, 20, 20); c[0] < 250 || c[3] < 250 {
		t.Errorf("left half should be red, got %v", c)
	}
	if c := px(img, 80, 20); c[3] != 0 {
		t.Errorf("right half should be masked out, got %v", c)
	}
}

func TestMaskShorthandAndComposite(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="width:100px;height:100px;background:blue;
		-webkit-mask: linear-gradient(black,black) no-repeat 0 0 / 50px 50px, linear-gradient(black,black);
		-webkit-mask-composite: xor"></div>`, 200, 200)
	b := p.tr.BoxOf(p.doc.GetElementByID("a"))
	ls := b.Style.MaskLayers()
	if len(ls) != 2 || ls[0].Repeat.X != css.RepeatStyleNoRepeat || ls[0].Composite != css.CompositeOpExclude {
		t.Fatalf("mask layers: %+v", ls)
	}
	img := paintPage(p, 200, 200)
	if c := px(img, 25, 25); c[3] != 0 {
		t.Errorf("xor region should be transparent, got %v", c)
	}
	if c := px(img, 75, 75); c[2] < 250 {
		t.Errorf("outside the top layer should be blue, got %v", c)
	}
}

func TestMaskUnloadedImageHides(t *testing.T) {
	// a mask image that fails to load is a transparent black layer
	p := layoutHTML(t, reset+`<div style="width:50px;height:50px;background:#000;mask-image:url(missing.svg)"></div>`, 100, 100)
	img := paintPage(p, 100, 100)
	if c := px(img, 25, 25); c[3] != 0 {
		t.Errorf("masked element painted: %v", c)
	}
}

func TestMaskSVGElement(t *testing.T) {
	if RenderSVG == nil {
		t.Skip("svg hooks not wired")
	}
}

func TestClipPathShapes(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="width:100px;height:100px;background:green;clip-path:circle(50%)"></div>
	<div id=b style="width:100px;height:100px;background:green;clip-path:inset(10px 20px 30px 40px)"></div>
	<div id=c style="width:100px;height:100px;background:green;clip-path:polygon(0 0, 100% 0, 0 100%)"></div>`, 200, 400)
	img := paintPage(p, 200, 400)
	if c := px(img, 50, 50); c[1] < 100 {
		t.Errorf("circle center not painted: %v", c)
	}
	if c := px(img, 3, 3); c[3] != 0 {
		t.Errorf("circle corner painted: %v", c)
	}
	// inset: visible x 40..80, y 110..170
	if c := px(img, 60, 140); c[1] < 100 {
		t.Errorf("inset inside not painted: %v", c)
	}
	if c := px(img, 30, 140); c[3] != 0 {
		t.Errorf("inset left outside painted: %v", c)
	}
	if c := px(img, 60, 180); c[3] != 0 {
		t.Errorf("inset bottom outside painted: %v", c)
	}
	// polygon triangle
	if c := px(img, 10, 210); c[1] < 100 {
		t.Errorf("triangle inside not painted: %v", c)
	}
	if c := px(img, 90, 290); c[3] != 0 {
		t.Errorf("triangle outside painted: %v", c)
	}
	// hit testing follows the clip
	a := p.doc.GetElementByID("a")
	if n, _ := p.tr.HitTest(50, 50); n != a {
		t.Errorf("hit center = %v", n)
	}
	if n, _ := p.tr.HitTest(2, 2); n == a {
		t.Error("hit outside the circle clip")
	}
}

func TestClipPathShapeGeometry(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=a style="margin:10px;width:100px;height:50px;border:5px solid;padding:5px;clip-path:ellipse(closest-side farthest-side) content-box"></div>
	<div id=b style="width:100px;height:100px;clip-path:path('M 0 0 H 50 V 50 Z')"></div>
	<div id=c style="width:100px;height:100px;clip-path:xywh(10px 20px 30px 40px round 5px)"></div>`, 400, 400)
	box := func(id string) *Box { return p.tr.BoxOf(p.doc.GetElementByID(id)) }
	ba := box("a")
	path, _, ok := basicShapePath(ba, &ba.Style.ClipPath)
	if !ok {
		t.Fatal("no path")
	}
	// content box: x 20..120, y 20..70; ellipse rx=50 (closest of 50/50), ry=25 (farthest of 25/25)
	bb := path.Bounds()
	if !near(bb.Min.X, 20) || !near(bb.Max.X, 120) || !near(bb.Min.Y, 20) || !near(bb.Max.Y, 70) {
		t.Errorf("ellipse bounds %v", bb)
	}
	bp := box("b")
	path, _, ok = basicShapePath(bp, &bp.Style.ClipPath)
	if !ok || !path.Contains(geom.Pt(bp.ax+40, bp.ay+10), gfx.NonZero) || path.Contains(geom.Pt(bp.ax+10, bp.ay+40), gfx.NonZero) {
		t.Errorf("path() clip wrong")
	}
	bc := box("c")
	path, _, _ = basicShapePath(bc, &bc.Style.ClipPath)
	bb = path.Bounds()
	if !near(bb.Min.X-bc.ax, 10) || !near(bb.Min.Y-bc.ay, 20) || !near(bb.W(), 30) || !near(bb.H(), 40) {
		t.Errorf("xywh bounds %v (box at %v,%v)", bb, bc.ax, bc.ay)
	}
}

func TestPathDataParser(t *testing.T) {
	for _, d := range []string{"M0 0L10 10", "m1,2 3,4 z", "M0 0 C1 1 2 2 3 3 S5 5 6 6", "M0 0Q1 1 2 2T4 4", "M0 0A5 5 0 1 0 10 10", "M0 0H10V10H0Z", "M1e2.5.5"} {
		if _, ok := parsePathData(d); !ok {
			t.Errorf("parse %q failed", d)
		}
	}
	for _, d := range []string{"", "L10 10", "garbage"} {
		if p, ok := parsePathData(d); ok && !p.Empty() {
			t.Errorf("parse %q should fail", d)
		}
	}
}

func TestFirstLetter(t *testing.T) {
	p := layoutHTML(t, reset+`<style>p::first-letter{float:left;font-size:60px;line-height:60px} q::first-letter{color:red}</style>
	<p id=p style="margin:0;width:300px">“Hello world, this is a paragraph with a drop cap.</p>`, 400, 300)
	pb := p.tr.BoxOf(p.doc.GetElementByID("p"))
	var fl *Box
	walkBoxes(pb, func(b *Box) bool {
		if b.pseudo == css.PseudoFirstLetter && b.kind != kindText && fl == nil {
			fl = b
		}
		return true
	})
	if fl == nil || fl.float != css.FloatLeft {
		t.Fatalf("no floated first-letter box: %+v", fl)
	}
	if len(fl.Kids) != 1 || fl.Kids[0].text != "“H" {
		t.Errorf("first-letter text = %q", fl.Kids[0].text)
	}
	if fl.H < 55 {
		t.Errorf("first-letter float height %.1f", fl.H)
	}
	// the first line starts right of the float
	if len(pb.lines) == 0 || pb.lines[0].frags[0].x < fl.W-1 {
		t.Errorf("first line not beside the drop cap")
	}
}

func TestFirstLetterNoRuleNoSplit(t *testing.T) {
	p := layoutHTML(t, reset+`<style>.x::first-letter{color:red}</style><p id=p>Hello</p><p class=x id=q>Hello</p>`, 400, 300)
	n := 0
	walkBoxes(p.tr.Root, func(b *Box) bool {
		if b.pseudo == css.PseudoFirstLetter && b.kind == kindInline {
			n++
		}
		return true
	})
	if n != 1 {
		t.Errorf("%d first-letter boxes, want 1", n)
	}
}

func TestFirstLine(t *testing.T) {
	p := layoutHTML(t, reset+`<style>#p::first-line{font-size:32px;color:rgb(0,0,255)}</style>
	<div id=p style="width:300px;line-height:normal">aaa bbb ccc ddd eee fff ggg hhh iii jjj kkk lll mmm nnn ooo ppp</div>`, 400, 300)
	pb := p.tr.BoxOf(p.doc.GetElementByID("p"))
	if len(pb.lines) < 2 {
		t.Fatalf("%d lines", len(pb.lines))
	}
	for _, fr := range pb.lines[0].frags {
		if fr.kind == fragText && (fr.style.FontSize != 32 || fr.style.Color.B != 255) {
			t.Errorf("first line frag style %v %v", fr.style.FontSize, fr.style.Color)
		}
	}
	for _, fr := range pb.lines[1].frags {
		if fr.kind == fragText && fr.style.FontSize != 16 {
			t.Errorf("second line frag font size %v", fr.style.FontSize)
		}
	}
	if pb.lines[0].h < 32 {
		t.Errorf("first line height %.1f", pb.lines[0].h)
	}
	if pb.lines[0].width > 300.5 {
		t.Errorf("first line overflows: %.1f", pb.lines[0].width)
	}
}

type frameRes struct {
	resource.Null
	got  geom.Rect
	node *dom.Node
}

func (f *frameRes) PaintFrame(c *gfx.Canvas, n *dom.Node, content geom.Rect) bool {
	f.got, f.node = content, n
	c.FillRect(content, gfx.SolidRGBA(0, 200, 0, 255))
	return true
}

func TestIframePaintAndHit(t *testing.T) {
	src := reset + `<iframe id=f style="margin:10px;border:5px solid black;padding:3px;width:100px;height:50px;transform:translateX(20px)"></iframe>`
	doc := html.ParseString(src, html.ParseOptions{})
	fr := &frameRes{}
	tr := Layout(doc, style.NewResolver(doc), fr, Viewport{W: 300, H: 200, DPR: 1})
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	tr.Paint(gfx.NewCanvas(img), geom.RectXYWH(0, 0, 300, 200))
	f := doc.GetElementByID("f")
	// the content rect is in user space, before the transform
	if fr.node != f || !near(fr.got.Min.X, 18) || !near(fr.got.Min.Y, 18) || !near(fr.got.W(), 100) {
		t.Errorf("PaintFrame got %v %v", fr.node, fr.got)
	}
	if i := img.PixOffset(60, 40); img.Pix[i+1] != 200 {
		t.Errorf("frame content not painted: %v", img.Pix[i:i+4])
	}
	n, fx, fy, ok := tr.FrameAt(20+18+12, 18+7)
	if !ok || n != f || !near(fx, 12) || !near(fy, 7) {
		t.Errorf("FrameAt = %v %v %v %v", n, fx, fy, ok)
	}
	if _, _, _, ok := tr.FrameAt(20+14, 15); ok {
		t.Errorf("FrameAt on the border should miss")
	}
	if r, ok := tr.ContentBox(f); !ok || !near(r.Min.X, 38) || !near(r.H(), 50) {
		t.Errorf("ContentBox = %v", r)
	}
}

func TestTransformedInlineImagePainted(t *testing.T) {
	// an atomic inline that is its own layer still paints its content
	p := layoutHTML(t, reset+`<canvas id=c width=40 height=40 style="transform:translateX(10px);background:blue"></canvas>`, 100, 100)
	img := paintPage(p, 100, 100)
	if c := px(img, 30, 20); c[2] < 250 {
		t.Errorf("transformed inline canvas not painted: %v", c)
	}
}
