package layout

import (
	"strings"
	"testing"

	"browser/resource"
	"browser/style"
)

func bandPage(n int) string {
	var b strings.Builder
	b.WriteString(`<body style="margin:0">`)
	for i := 0; i < n; i++ {
		b.WriteString(`<div style="height:100px;background:#eee;border-bottom:1px solid red" id=d` + string(rune('a'+i)) + `>text</div>`)
	}
	return b.String()
}

func TestBandHashesStableAndLocal(t *testing.T) {
	p := layoutHTML(t, bandPage(10), 400, 300)
	if !p.tr.ScrollLayerSplit() {
		t.Fatal("simple page not splittable")
	}
	h1 := p.tr.BandHashes(256)
	// a fresh layout of the same document hashes the same
	tr2 := Layout(p.doc, style.NewResolver(p.doc), resource.Null{}, Viewport{W: 400, H: 300, DPR: 1})
	h2 := tr2.BandHashes(256)
	if len(h1) != len(h2) {
		t.Fatalf("band count %d vs %d", len(h1), len(h2))
	}
	for i := range h1 {
		if h1[i] != h2[i] {
			t.Errorf("band %d changed across identical layouts", i)
		}
	}
	// a change in the 6th div (y 505-606) touches bands 1 and 2 only
	p.doc.GetElementByID("df").SetAttribute("style", "height:100px;background:#0f0;border-bottom:1px solid red")
	tr3 := Layout(p.doc, style.NewResolver(p.doc), resource.Null{}, Viewport{W: 400, H: 300, DPR: 1})
	h3 := tr3.BandHashes(256)
	for i := range h1 {
		changed := h1[i] != h3[i]
		want := i == 1 || i == 2
		if changed != want {
			t.Errorf("band %d changed=%v, want %v", i, changed, want)
		}
	}
}

func TestScrollLayerSplit(t *testing.T) {
	fixedLast := `<body style="margin:0"><div style="height:2000px">x</div><div style="position:fixed;top:0;height:20px;width:100%;background:red;z-index:3"></div>`
	if p := layoutHTML(t, fixedLast, 400, 300); !p.tr.ScrollLayerSplit() {
		t.Error("fixed header on top: want splittable")
	}
	// positioned content painted above the fixed element
	interleaved := `<body style="margin:0"><div style="position:fixed;top:0;height:20px;width:100%;background:red"></div><div style="position:relative;height:2000px">x</div>`
	if p := layoutHTML(t, interleaved, 400, 300); p.tr.ScrollLayerSplit() {
		t.Error("fixed element below scrolling content: want unsplittable")
	}
	fixedBg := `<body style="margin:0;background:linear-gradient(red,blue) fixed"><div style="height:2000px"></div>`
	if p := layoutHTML(t, fixedBg, 400, 300); p.tr.ScrollLayerSplit() {
		t.Error("background-attachment: fixed: want unsplittable")
	}
}
