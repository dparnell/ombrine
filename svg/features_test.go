package svg

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/internal/geom"
	"browser/resource"
	"browser/style"
)

func hitID(t *testing.T, doc *dom.Document, x, y float64) string {
	t.Helper()
	root := doc.DocumentElement()
	w, h, _, _ := IntrinsicSize(root, nil)
	n := HitTest(root, style.NewResolver(doc), geom.RectXYWH(0, 0, w, h), geom.Pt(x, y))
	if n == nil {
		return ""
	}
	return n.GetAttr("id")
}

func TestHitTestClipPath(t *testing.T) {
	doc := parseSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<clipPath id="c"><circle cx="50" cy="50" r="20"/></clipPath>
		<clipPath id="obb" clipPathUnits="objectBoundingBox"><rect width="0.5" height="1"/></clipPath>
		<clipPath id="nested" clip-path="url(#c)"><rect x="0" y="0" width="50" height="100"/></clipPath>
		<rect id="under" width="100" height="100" fill="blue"/>
		<rect id="a" width="100" height="40" fill="red" clip-path="url(#c)"/>
		<g clip-path="url(#obb)"><rect id="b" x="0" y="60" width="100" height="20" fill="lime"/></g>
		<rect id="n" x="0" y="80" width="100" height="20" fill="red" clip-path="url(#nested)"/>
		<rect id="shape" x="0" y="0" width="20" height="20" style="clip-path: circle(5px at 10px 10px)"/>
	</svg>`)
	cases := []struct {
		x, y float64
		want string
	}{
		{50, 35, "a"},     // inside the circle and the rect
		{5, 35, "under"},  // rect area but clipped
		{20, 70, "b"},     // left half of the group's bbox
		{80, 70, "under"}, // clipped by the obb clip
		{40, 69, "b"},     // still left half
		{10, 10, "shape"}, // basic shape clip
		{1, 1, "under"},   // outside the basic shape
		{45, 85, "under"}, // nested: inside rect, outside circle (circle bottom is y=70)
	}
	for _, c := range cases {
		if got := hitID(t, doc, c.x, c.y); got != c.want {
			t.Errorf("hit(%v,%v) = %q want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestHitTestMask(t *testing.T) {
	doc := parseSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="100" height="100">
			<rect width="50" height="100" fill="white"/>
			<rect x="50" width="25" height="100" fill="#333"/>
		</mask>
		<mask id="ma" style="mask-type: alpha" maskContentUnits="objectBoundingBox"><rect width="1" height="0.5" fill="black"/></mask>
		<rect id="under" width="100" height="100" fill="blue"/>
		<rect id="m1" width="100" height="40" fill="red" mask="url(#m)"/>
		<rect id="m2" y="60" width="100" height="40" fill="red" style="mask: url(#ma)"/>
	</svg>`)
	cases := []struct {
		x, y float64
		want string
	}{
		{20, 20, "m1"},
		{60, 20, "under"}, // luminance 0.2 < threshold
		{90, 20, "under"}, // no mask content
		{20, 70, "m2"},    // alpha mask, obb, rect covers top half of bbox (y 60..80)
		{20, 90, "under"},
	}
	for _, c := range cases {
		if got := hitID(t, doc, c.x, c.y); got != c.want {
			t.Errorf("hit(%v,%v) = %q want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestMaskShorthandAndAttr(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="20">
		<style>.nomask { mask: none }</style>
		<mask id="m"><rect width="100" height="100" fill="white" x="-50"/></mask>
		<mask id="none"><rect width="1" height="1" fill="black"/></mask>
		<rect x="0" width="20" height="20" fill="lime" style="mask: url(#m)"/>
		<rect x="20" width="20" height="20" fill="lime" mask="url(#none)" class="nomask"/>
		<rect x="40" width="20" height="20" fill="lime" mask="url(#none)"/>
	</svg>`
	img := render(t, src, 60, 20)
	wantPx(t, img, 10, 10, lime, 2)
	wantPx(t, img, 30, 10, lime, 2) // author mask:none beats the attribute
	wantPx(t, img, 50, 10, color.NRGBA{}, 2)
}

func TestForeignObjectHook(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<foreignObject id="fo" x="10" y="20" width="30" height="40" transform="translate(5,5)">
			<div xmlns="http://www.w3.org/1999/xhtml" id="d">hi</div>
		</foreignObject>
		<switch><foreignObject id="sw" requiredExtensions="http://www.w3.org/1999/xhtml" width="10" height="10"/><rect id="fb" width="10" height="10"/></switch>
	</svg>`
	doc := parseSVG(t, src)
	var gotBox geom.Rect
	var gotM geom.Matrix
	calls := 0
	old, oldHit := RenderForeignObject, HitTestForeignObject
	defer func() { RenderForeignObject, HitTestForeignObject = old, oldHit }()
	RenderForeignObject = func(c *gfx.Canvas, fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect) {
		if fo.GetAttr("id") != "fo" {
			return
		}
		calls++
		gotBox, gotM = box, c.Transform()
		c.FillRect(geom.RectXYWH(box.Min.X, box.Min.Y, 100, 100), solid(css.RGB(0, 255, 0), 1)) // overflow is clipped
	}
	img := RenderDocument(doc, 100, 100, nil)
	if calls != 1 || gotBox != geom.RectXYWH(10, 20, 30, 40) {
		t.Fatalf("hook calls=%d box=%v", calls, gotBox)
	}
	if p := gotM.Apply(geom.Pt(0, 0)); p != geom.Pt(5, 5) {
		t.Errorf("transform = %v", gotM)
	}
	wantPx(t, img, 20, 30, lime, 2)
	wantPx(t, img, 50, 30, color.NRGBA{}, 2) // clipped at the box
	if b := BBox(doc.GetElementByID("fo"), style.NewResolver(doc)); b != geom.RectXYWH(10, 20, 30, 40) {
		t.Errorf("bbox = %v", b)
	}
	// Hit testing goes through the hook with local coordinates.
	var hp geom.Point
	HitTestForeignObject = func(fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect, p geom.Point) *dom.Node {
		hp = p
		if fo.GetAttr("id") == "fo" {
			return doc.GetElementByID("d")
		}
		return nil
	}
	if got := hitID(t, doc, 20, 30); got != "d" || hp != geom.Pt(15, 25) {
		t.Errorf("hit = %q at %v", got, hp)
	}
	// With the hook wired, switch picks the foreignObject.
	if got := hitID(t, doc, 5, 5); got == "fb" {
		t.Errorf("switch chose the fallback")
	}
	RenderForeignObject = nil
	if got := hitID(t, doc, 5, 5); got != "fb" {
		t.Errorf("without hook switch hit = %q, want fallback", got)
	}
	_ = image.Rect
}

func TestFilterPaintAndBackgroundInputs(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="30">
		<filter id="fp" x="0" y="0" width="1" height="1"><feMerge><feMergeNode in="FillPaint"/></feMerge></filter>
		<filter id="sp" x="0" y="0" width="1" height="1"><feOffset in="StrokePaint"/></filter>
		<filter id="bg" x="0" y="0" width="1" height="1"><feColorMatrix in="BackgroundImage" type="matrix" values="0 0 1 0 0  0 1 0 0 0  1 0 0 0 0  0 0 0 1 0"/></filter>
		<filter id="ba" x="0" y="0" width="1" height="1"><feFlood flood-color="lime" result="f"/><feComposite in="f" in2="BackgroundAlpha" operator="in"/></filter>
		<rect x="0" width="30" height="30" fill="lime" filter="url(#fp)"><title>fill paint fills the whole region</title></rect>
		<circle cx="45" cy="15" r="3" fill="red" stroke="blue" filter="url(#sp)"/>
		<rect x="60" width="30" height="15" fill="red"/>
		<rect x="60" width="30" height="30" fill="none" filter="url(#bg)" pointer-events="all"/>
	</svg>`
	img := render(t, src, 90, 30)
	wantPx(t, img, 15, 15, lime, 2)
	wantPx(t, img, 43, 13, blue, 2) // StrokePaint plane over the circle's filter region (its bbox)
	wantPx(t, img, 75, 5, blue, 2)  // red backdrop with R/B swapped
}

func TestFilterUnderRotation(t *testing.T) {
	// A horizontal-only blur in user space becomes vertical after a 90°
	// rotation: the filter runs in the element's (rotated) user space.
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<filter id="b" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="4 0"/></filter>
		<g transform="rotate(90 50 50)"><rect x="30" y="30" width="40" height="40" fill="blue" filter="url(#b)"/></g>
		<g transform="translate(0,0) skewX(0)"/>
	</svg>`
	img := render(t, src, 100, 100)
	// Left/right edges (user y edges after rotation) stay sharp.
	if a := px(img, 28, 50).A; a > 10 {
		t.Errorf("left of the rect alpha %d, want sharp edge", a)
	}
	if a := px(img, 32, 50).A; a < 245 {
		t.Errorf("inside left edge alpha %d", a)
	}
	// Top/bottom edges are blurred.
	if a := px(img, 50, 28).A; a < 30 || a > 200 {
		t.Errorf("above the rect alpha %d, want blurred", a)
	}
	// Skew: blur stays finite and the shape stays put.
	src2 := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<filter id="b"><feGaussianBlur stdDeviation="2"/></filter>
		<rect x="30" y="30" width="40" height="40" fill="blue" filter="url(#b)" transform="skewX(30)"/>
	</svg>`
	img2 := render(t, src2, 100, 100)
	// Center of the skewed rect: (50+tan30*50, 50) ≈ (78.9, 50).
	wantPx(t, img2, 79, 50, blue, 3)
}

func TestTextLengthAndVertical(t *testing.T) {
	doc := parseSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="300">
		<text id="nat" x="10" y="30" font-size="20">Spacing</text>
		<text id="sp" x="10" y="30" font-size="20" textLength="200">Spacing</text>
		<text id="gl" x="10" y="60" font-size="20" textLength="200" lengthAdjust="spacingAndGlyphs">Glyphs</text>
		<text id="v" x="250" y="10" font-size="20" writing-mode="vertical-rl">Vertical</text>
		<text id="vu" x="280" y="10" font-size="20" writing-mode="vertical-rl" style="text-orientation: upright">ABC</text>
		<text id="vm" x="200" y="150" font-size="20" writing-mode="vertical-lr" text-anchor="middle">日本語</text>
	</svg>`)
	rs := style.NewResolver(doc)
	bb := func(id string) geom.Rect { return BBox(doc.GetElementByID(id), rs) }
	nat, sp, gl := bb("nat"), bb("sp"), bb("gl")
	if !(sp.W() > nat.W()+50 && sp.W() <= 201) {
		t.Errorf("textLength spacing width %v (natural %v)", sp.W(), nat.W())
	}
	if d := gl.W() - 200; d > 0.5 || d < -0.5 {
		t.Errorf("spacingAndGlyphs width %v, want 200", gl.W())
	}
	if gl.Min.X < 9.5 || gl.Min.X > 10.5 {
		t.Errorf("spacingAndGlyphs starts at %v", gl.Min.X)
	}
	v := bb("v")
	if !(v.H() > 2*v.W()) || v.Min.Y < 9 {
		t.Errorf("vertical bbox %v", v)
	}
	if v.Min.X > 250 || v.Max.X < 250 {
		t.Errorf("vertical text not centered on x=250: %v", v)
	}
	vu := bb("vu")
	if !(vu.H() > 2.5*vu.W()) {
		t.Errorf("upright bbox %v", vu)
	}
	vm := bb("vm")
	if c := (vm.Min.Y + vm.Max.Y) / 2; c < 145 || c > 155 {
		t.Errorf("text-anchor middle in vertical text: center %v (%v)", c, vm)
	}
	img := RenderDocument(doc, 300, 300, nil)
	_ = img
}

func TestPaintOrderEdgeCases(t *testing.T) {
	// Stroke first: the fill covers the inner half of the stroke.
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="40">
		<rect x="10" y="10" width="20" height="20" fill="lime" stroke="red" stroke-width="10" paint-order="stroke"/>
		<rect x="60" y="10" width="20" height="20" fill="lime" stroke="red" stroke-width="10"/>
		<rect x="0" y="0" width="1" height="1" fill="none" paint-order="markers stroke"/>
	</svg>`
	img := render(t, src, 100, 40)
	wantPx(t, img, 12, 12, lime, 2) // inner stroke half hidden by the fill
	wantPx(t, img, 7, 20, red, 2)   // outer half visible
	wantPx(t, img, 62, 12, red, 2)  // normal order: stroke on top
	if got := paintOrder("markers stroke"); got != [3]int{2, 1, 0} {
		t.Errorf("paintOrder(markers stroke) = %v", got)
	}
	if got := paintOrder("normal"); got != [3]int{0, 1, 2} {
		t.Errorf("normal = %v", got)
	}
	if got := paintOrder("stroke stroke"); got != [3]int{0, 1, 2} {
		t.Errorf("invalid duplicate = %v", got)
	}
	// Text with paint-order stroke.
	src2 := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="60">
		<text x="10" y="45" font-size="40" fill="lime" stroke="red" stroke-width="6" paint-order="stroke">I</text>
	</svg>`
	img2 := render(t, src2, 100, 60)
	found := false
	for x := 10; x < 30 && !found; x++ {
		if near(px(img2, x, 30), lime, 2) {
			found = true
		}
	}
	if !found {
		t.Error("text fill not on top of the stroke")
	}
}

func TestStrokeLinejoinArcs(t *testing.T) {
	// Straight segments: arcs behaves like miter-clip (clipped, not
	// beveled, beyond the miter limit).
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">
		<path d="M20,90 L50,10 L80,90" fill="none" stroke="black" stroke-width="10" stroke-linejoin="arcs" stroke-miterlimit="2"/>
		<path d="M120,90 L150,10 L180,90" fill="none" stroke="black" stroke-width="10" stroke-linejoin="miter" stroke-miterlimit="2"/>
	</svg>`
	img := render(t, src, 200, 100)
	if a := px(img, 50, 4).A; a < 128 {
		t.Errorf("arcs (miter-clip) tip alpha %d, want clipped miter present", a)
	}
	if a := px(img, 150, 4).A; a > 10 {
		t.Errorf("miter beyond limit should bevel, alpha %d", a)
	}
	// Curved segments: the join extends beyond the bevel.
	src2 := `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="120">
		<path d="M20,90 A40,40 0 0 1 80,90 A40,40 0 0 1 140,90" fill="none" stroke="black" stroke-width="16" stroke-linejoin="arcs" stroke-miterlimit="8"/>
	</svg>`
	src3 := strings.Replace(src2, `stroke-linejoin="arcs"`, `stroke-linejoin="bevel"`, 1)
	a := render(t, src2, 160, 120)
	b := render(t, src3, 160, 120)
	if !(px(a, 80, 101).A > 128 && px(b, 80, 101).A < 10) {
		t.Errorf("arcs join below the vertex: arcs %d bevel %d", px(a, 80, 101).A, px(b, 80, 101).A)
	}
	segs := parsePathData("M20,90 A40,40 0 0 1 80,90 A40,40 0 0 1 140,90").segs
	if !hasCurvedJoin(segs) || len(joinsOf(segs)) != 1 {
		t.Errorf("joins = %d", len(joinsOf(segs)))
	}
}
