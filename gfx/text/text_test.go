package text

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"browser/gfx"
	"browser/gfx/internal/golden"
	"browser/internal/geom"
)

// goOnlyDB returns a DB without system fonts (deterministic).
func goOnlyDB() *FontDB {
	db := NewFontDB()
	db.SetSystemFontDirs(nil)
	return db
}

func TestEmbeddedFacesAndMetrics(t *testing.T) {
	db := goOnlyDB()
	f := db.Match([]string{"sans-serif"}, 400, StyleNormal, 100)
	if f.Family() != "Go" {
		t.Fatalf("family %q", f.Family())
	}
	m := f.Metrics()
	if !(m.Ascent > 0.8 && m.Ascent < 1.1) || !(m.Descent > 0.1 && m.Descent < 0.4) {
		t.Errorf("ascent/descent %v %v", m.Ascent, m.Descent)
	}
	if !(m.XHeight > 0.4 && m.XHeight < 0.6) || !(m.CapHeight > 0.6 && m.CapHeight < 0.8) {
		t.Errorf("x/cap height %v %v", m.XHeight, m.CapHeight)
	}
	if !(m.UnderlinePosition > 0 && m.UnderlineThickness > 0) || !(m.StrikeoutPosition < 0) {
		t.Errorf("decoration metrics %+v", m)
	}
	mono := db.Match([]string{"monospace"}, 400, StyleNormal, 100)
	if mono.Family() != "Go Mono" {
		t.Errorf("monospace → %q", mono.Family())
	}
	wi := Measure(mono, 10, "iiii", ShapeOptions{})
	wm := Measure(mono, 10, "MMMM", ShapeOptions{})
	if math.Abs(wi-wm) > 1e-9 {
		t.Errorf("mono advances differ: %v vs %v", wi, wm)
	}
}

func TestGlyphOutlineOrientation(t *testing.T) {
	db := goOnlyDB()
	f := db.Match([]string{"Go"}, 400, StyleNormal, 100)
	g, ok := f.GlyphIndex('H')
	if !ok {
		t.Fatal("no H")
	}
	b := f.GlyphPath(g).Bounds()
	// y-down: glyph is above the baseline → negative y; top ≈ cap height
	if !(b.Min.Y < -0.6 && b.Max.Y <= 0.01) {
		t.Errorf("H bounds %v", b)
	}
	if math.Abs(-b.Min.Y-f.Metrics().CapHeight) > 0.02 {
		t.Errorf("H top %v vs capheight %v", -b.Min.Y, f.Metrics().CapHeight)
	}
}

func TestShapeKerningSpacingClusters(t *testing.T) {
	db := goOnlyDB()
	f := db.Match([]string{"Go"}, 400, StyleNormal, 100)
	s := "a b\u0301c"
	gs := Shape(f, 10, s, ShapeOptions{LetterSpacing: 2, WordSpacing: 5, NoKerning: true})
	base := Shape(f, 10, s, ShapeOptions{NoKerning: true})
	// 4 base chars get letter spacing, one space gets word spacing; the
	// combining mark gets neither.
	if d := gs.Width() - base.Width(); math.Abs(d-(4*2+5)) > 1e-9 {
		t.Errorf("spacing delta %v", d)
	}
	// the combining acute shares the cluster of 'b'
	for _, g := range gs {
		if g.Cluster == 4 { // byte offset of U+0301
			t.Errorf("mark has its own cluster")
		}
	}
	if gs[3].Cluster != 2 {
		t.Errorf("mark cluster %d", gs[3].Cluster)
	}
	// soft hyphen and ZWSP produce no glyphs
	if n := len(Shape(f, 10, "a\u00adb\u200bc", ShapeOptions{})); n != 3 {
		t.Errorf("ignorables produced %d glyphs", n)
	}
	// RTL: visual order reversed and brackets mirrored
	r := Shape(f, 10, "(ab", ShapeOptions{RTL: true})
	pg, _ := f.GlyphIndex(')')
	if r[2].ID != pg || r[2].Cluster != 0 || r[0].Cluster != 2 {
		t.Errorf("rtl shaping %+v", r)
	}
}

func TestCSSMatching(t *testing.T) {
	db := goOnlyDB()
	cases := []struct {
		w     int
		st    Style
		wantW int
		wantS Style
		synth [2]bool
	}{
		{400, StyleNormal, 400, StyleNormal, [2]bool{}},
		{500, StyleNormal, 500, StyleNormal, [2]bool{}},
		{450, StyleNormal, 500, StyleNormal, [2]bool{}}, // 400..500: up to 500 first
		{300, StyleNormal, 400, StyleNormal, [2]bool{}}, // lighter missing → heavier ascending
		{600, StyleNormal, 700, StyleNormal, [2]bool{}},
		{900, StyleItalic, 700, StyleItalic, [2]bool{}},
		{400, StyleOblique, 400, StyleItalic, [2]bool{}}, // oblique → italic
	}
	for _, c := range cases {
		f := db.Match([]string{"Go"}, c.w, c.st, 100)
		bf := baseFace(f)
		if bf.Weight() != c.wantW || bf.Style() != c.wantS {
			t.Errorf("match(%d,%v) = %d %v", c.w, c.st, bf.Weight(), bf.Style())
		}
	}
	// Go Mono has no medium: 500 → 400 (CSS: for 500 try 400 first)
	if w := baseFace(db.Match([]string{"Go Mono"}, 500, StyleNormal, 100)).Weight(); w != 400 {
		t.Errorf("mono 500 → %d", w)
	}
	// Synthetic: Smallcaps has no bold
	sf := db.Match([]string{"Go Smallcaps"}, 700, StyleNormal, 100)
	if b, _ := syntheticFlags(sf); !b {
		t.Errorf("expected synthetic bold")
	}
	// unknown families fall through to the next family / default
	f := db.Match([]string{"No Such Font", "monospace"}, 400, StyleNormal, 100)
	if f.Family() != "Go Mono" {
		t.Errorf("family list fallthrough: %q", f.Family())
	}
}

func TestSyntheticBoldIsBolder(t *testing.T) {
	db := goOnlyDB()
	reg := db.Match([]string{"Go Smallcaps"}, 400, StyleNormal, 100)
	bold := db.Match([]string{"Go Smallcaps"}, 700, StyleNormal, 100)
	ink := func(f Face) float64 {
		img := image.NewRGBA(image.Rect(0, 0, 200, 40))
		c := gfx.NewCanvas(img)
		DrawText(c, Shape(f, 24, "Bold", ShapeOptions{}), geom.Pt(4, 30), color.NRGBA{0, 0, 0, 255})
		s := 0.0
		for i := 3; i < len(img.Pix); i += 4 {
			s += float64(img.Pix[i])
		}
		return s
	}
	a, b := ink(reg), ink(bold)
	if !(b > a*1.1) {
		t.Errorf("synthetic bold ink %v vs %v", b, a)
	}
	// Synthetic oblique: a family with only an upright face, asked for
	// italic, leans right (top of "I" is right of its bottom).
	if _, err := db.AddWebFont("Upright", goregular.TTF, WebFontDescriptor{}); err != nil {
		t.Fatal(err)
	}
	obl := db.Match([]string{"Upright"}, 400, StyleItalic, 100)
	if _, o := syntheticFlags(obl); !o {
		t.Fatalf("expected synthetic oblique")
	}
	run := Shape(obl, 100, "I", ShapeOptions{})
	ob := run.Path(geom.Pt(0, 0)).Bounds()
	up := Shape(db.Match([]string{"Upright"}, 400, StyleNormal, 100), 100, "I", ShapeOptions{}).Path(geom.Pt(0, 0)).Bounds()
	lean := (ob.Max.X - ob.Min.X) - (up.Max.X - up.Min.X)
	want := syntheticObliqueSkew * (up.Max.Y - up.Min.Y)
	if math.Abs(lean-want) > 1 {
		t.Errorf("oblique lean %v want %v", lean, want)
	}
	if ob.Max.X <= up.Max.X {
		t.Errorf("oblique should lean right")
	}
}

func TestDrawTextMaskVsPath(t *testing.T) {
	defer func(c float64) { SmallTextContrast = c }(SmallTextContrast)
	SmallTextContrast = 0 // path fills use linear coverage
	db := goOnlyDB()
	f := db.Match([]string{"Go"}, 400, StyleNormal, 100)
	run := Shape(f, 18, "Hello", ShapeOptions{})
	render := func(run Glyphs, path bool) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 80, 30))
		c := gfx.NewCanvas(img)
		if path {
			c.Fill(run.Path(geom.Pt(3, 22)), gfx.NonZero, color.NRGBA{0, 0, 0, 255})
		} else {
			DrawText(c, run, geom.Pt(3, 22), color.NRGBA{0, 0, 0, 255})
		}
		return img
	}
	// A single glyph at an integer position: identical coverage.
	one := run[:1]
	a, b := render(one, false), render(one, true)
	for i := 3; i < len(a.Pix); i += 4 {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d < -1 || d > 1 {
			t.Fatalf("single glyph mask/path differ at %d: %d vs %d", i/4, a.Pix[i], b.Pix[i])
		}
	}
	// Whole run: positions are quantized to 1/4 px, so compare ink.
	ink := func(img *image.RGBA) float64 {
		s := 0.0
		for i := 3; i < len(img.Pix); i += 4 {
			s += float64(img.Pix[i])
		}
		return s
	}
	ia, ib := ink(render(run, false)), ink(render(run, true))
	if math.Abs(ia-ib)/ib > 0.01 {
		t.Errorf("run ink differs: mask %v path %v", ia, ib)
	}
	// rotated text renders (path mode) and stays within expected bounds
	c := image.NewRGBA(image.Rect(0, 0, 80, 80))
	cv := gfx.NewCanvas(c)
	cv.Translate(40, 40)
	cv.Rotate(math.Pi / 2)
	DrawText(cv, run, geom.Pt(0, 0), color.NRGBA{0, 0, 0, 255})
	if c.Pix[c.PixOffset(35, 55)+3] == 0 && c.Pix[c.PixOffset(30, 60)+3] == 0 {
		// rotated 90° clockwise: text runs downward from (40,40), glyphs to the left of x=40
		found := false
		for y := 40; y < 80 && !found; y++ {
			for x := 20; x < 40; x++ {
				if c.Pix[c.PixOffset(x, y)+3] > 0 {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("rotated text not found")
		}
	}
}

func TestWebFont(t *testing.T) {
	db := goOnlyDB()
	f, err := db.AddWebFont("My Font", goregular.TTF, WebFontDescriptor{Weight: [2]int{100, 900}})
	if err != nil {
		t.Fatal(err)
	}
	m := db.Match([]string{"my font"}, 650, StyleNormal, 100)
	if m.Family() != "My Font" || baseFace(m).ID() != f.ID() {
		t.Errorf("web font not matched: %q", m.Family())
	}
	// weight range covers 650 → no synthetic bold
	if b, _ := syntheticFlags(m); b {
		t.Errorf("unexpected synthetic bold for ranged web font")
	}
	// garbage is rejected without panicking
	if _, err := db.AddWebFont("Bad", []byte("wOFFxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"), WebFontDescriptor{}); err == nil {
		t.Errorf("expected error for garbage")
	}
	if _, err := db.AddWebFont("Bad", goregular.TTF[:1000], WebFontDescriptor{}); err == nil {
		t.Errorf("expected error for truncated font")
	}
	// WOFF2 from the woff package's testdata, if present
	matches, _ := filepath.Glob("woff/testdata/*.woff2")
	for _, p := range matches {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if _, err := db.AddWebFont("W2", data, WebFontDescriptor{}); err != nil {
			t.Errorf("woff2 %s: %v", p, err)
		}
	}
}

func TestUnicodeRange(t *testing.T) {
	db := goOnlyDB()
	_, err := db.AddWebFont("Digits", goregular.TTF, WebFontDescriptor{UnicodeRanges: [][2]rune{{'0', '9'}}})
	if err != nil {
		t.Fatal(err)
	}
	m := db.Match([]string{"Digits", "monospace"}, 400, StyleNormal, 100).(*MatchedFace)
	if m.FaceForRune('5').Family() != "Digits" || m.FaceForRune('a').Family() != "Go Mono" {
		t.Errorf("unicode-range fallback: %q %q", m.FaceForRune('5').Family(), m.FaceForRune('a').Family())
	}
}

func TestSystemFontsAndFallback(t *testing.T) {
	if _, err := os.Stat("/usr/share/fonts"); err != nil {
		t.Skip("no system fonts")
	}
	db := NewFontDB()
	fams := db.Families()
	if len(fams) < 3 {
		t.Skip("few system fonts")
	}
	f := db.Match([]string{"sans-serif"}, 400, StyleNormal, 100)
	t.Logf("sans-serif → %s (%d families indexed)", f.Family(), len(fams))
	// A CJK character should resolve to some face covering it if any exists.
	mf := f.(*MatchedFace)
	cjk := mf.FaceForRune('日')
	if _, ok := cjk.GlyphIndex('日'); !ok {
		t.Logf("no CJK font installed")
	} else {
		t.Logf("日 → %s", cjk.Family())
	}
}

func TestSegmentationWrappers(t *testing.T) {
	b := BreakOpportunities("hello world")
	if len(b) != 2 || b[0] != 6 || b[1] != 11 {
		t.Errorf("breaks %v", b)
	}
	g := GraphemeBoundaries("e\u0301x")
	if len(g) != 3 || g[1] != 3 {
		t.Errorf("graphemes %v", g)
	}
}

func TestGoldenText(t *testing.T) {
	// The reference predates the small-text contrast boost (see
	// TestSmallTextContrast); render it with linear coverage.
	defer func(c float64) { SmallTextContrast = c }(SmallTextContrast)
	SmallTextContrast = 0
	db := goOnlyDB()
	img := image.NewRGBA(image.Rect(0, 0, 260, 120))
	c := gfx.NewCanvas(img)
	c.FillRect(geom.RectXYWH(0, 0, 260, 120), color.NRGBA{255, 255, 255, 255})
	ink := color.NRGBA{20, 20, 30, 255}
	DrawText(c, Shape(db.Match([]string{"Go"}, 400, StyleNormal, 100), 16, "Regular AVAWAY 0123", ShapeOptions{}), geom.Pt(6, 20), ink)
	DrawText(c, Shape(db.Match([]string{"Go"}, 700, StyleItalic, 100), 16, "Bold Italic", ShapeOptions{}), geom.Pt(6, 42), ink)
	DrawText(c, Shape(db.Match([]string{"monospace"}, 400, StyleNormal, 100), 13, "mono {x: 1}", ShapeOptions{}), geom.Pt(6, 62), ink)
	DrawText(c, Shape(db.Match([]string{"Go Smallcaps"}, 800, StyleNormal, 100), 15, "Synthetic Bold", ShapeOptions{}), geom.Pt(6, 84), ink)
	g := gfx.NewLinearGradient(140, 0, 250, 0)
	g.AddColorStop(0, color.NRGBA{220, 30, 60, 255})
	g.AddColorStop(1, color.NRGBA{30, 60, 220, 255})
	c.Save()
	c.Translate(150, 100)
	c.Rotate(-0.4)
	DrawText(c, Shape(db.Match([]string{"Go"}, 700, StyleNormal, 100), 22, "Rotated", ShapeOptions{}), geom.Pt(0, 0), g)
	c.Restore()
	StrokeText(c, Shape(db.Match([]string{"Go"}, 400, StyleNormal, 100), 26, "Ab", ShapeOptions{}), geom.Pt(6, 112), gfx.StrokeStyle{Width: 1}, ink)
	golden.Check(t, "text", img, 2, 8)
}

// BenchmarkPageText draws ~6000 glyphs (a 1280×800 page of 14px text).
func BenchmarkPageText(b *testing.B) {
	db := goOnlyDB()
	f := db.Match([]string{"sans-serif"}, 400, StyleNormal, 100)
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	c := gfx.NewCanvas(img)
	line := "The quick brown fox jumps over the lazy dog. Pack my box with five dozen liquor jugs, 0123456789!"
	run := Shape(f, 14, line, ShapeOptions{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for y := 0; y < 45; y++ {
			// reshape each line as layout would
			run = Shape(f, 14, line, ShapeOptions{})
			DrawText(c, run, geom.Pt(10.3, 16+float64(y)*17.5), color.NRGBA{0, 0, 0, 255})
		}
	}
}
