package text

import (
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"testing"
	"time"

	"browser/gfx"
	"browser/gfx/text/otcolor"
	"browser/internal/geom"
)

const notoColorEmojiPath = "/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf"

func whiteCanvas(w, h int) (*gfx.Canvas, *image.RGBA) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := gfx.NewCanvas(img)
	c.FillRect(geom.RectXYWH(0, 0, float64(w), float64(h)), gfx.SolidRGBA(255, 255, 255, 255))
	return c, img
}

func px(img *image.RGBA, x, y int) color.RGBA {
	return img.RGBAAt(x, y)
}

// glyphRun lays out the runes of s with face at size (no shaping).
func glyphRun(t *testing.T, face Face, size float64, s string) Glyphs {
	t.Helper()
	var run Glyphs
	x := 0.0
	for i, r := range s {
		g, ok := face.GlyphIndex(r)
		if !ok {
			t.Fatalf("no glyph for %q", r)
		}
		adv := face.Advance(g) * size
		run = append(run, Glyph{Face: face, ID: g, Size: size, Cluster: i, X: x, Advance: adv})
		x += adv
	}
	return run
}

func loadTestFont(t *testing.T, name string) (*FontDB, Face) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	db := goOnlyDB()
	f, err := db.AddWebFont("T", data, WebFontDescriptor{})
	if err != nil {
		t.Fatal(err)
	}
	return db, f
}

func near(c color.RGBA, r, g, b uint8, tol int) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, r) <= tol && d(c.G, g) <= tol && d(c.B, b) <= tol
}

var magenta = gfx.SolidRGBA(255, 0, 255, 255)

func TestCOLRv0Draw(t *testing.T) {
	db, f := loadTestFont(t, "colrv0.ttf")
	gA, _ := f.GlyphIndex('A')
	gC, _ := f.GlyphIndex('C')
	if !IsColorGlyph(f, gA) || IsColorGlyph(f, gC) {
		t.Fatal("IsColorGlyph")
	}
	mf := db.Match([]string{"T"}, 400, StyleNormal, 100)
	if !IsColorGlyph(mf, gA) {
		t.Fatal("IsColorGlyph through MatchedFace")
	}
	if !IsColorGlyph(&synthFace{Face: f, bold: true}, gA) {
		t.Fatal("IsColorGlyph through synthFace")
	}
	// size 100: font unit u → 0.1px; "A" at pen 10: sqL x 20..60, sqR 60..100,
	// y from baseline 90 up to 20.
	c, img := whiteCanvas(340, 110)
	DrawText(c, glyphRun(t, f, 100, "ABC"), geom.Pt(10, 90), magenta)
	checks := []struct {
		x, y    int
		r, g, b uint8
		what    string
	}{
		{40, 55, 255, 0, 0, "A left layer: palette red"},
		{80, 55, 255, 0, 255, "A right layer: foreground (text paint)"},
		{140, 55, 0, 255, 0, "B bottom layer: green"},
		{180, 55, 0, 0, 255, "B top layer: blue over green"},
		{240, 55, 255, 0, 255, "C plain glyph: text paint"},
		{280, 55, 255, 0, 255, "C plain glyph: text paint"},
		{40, 10, 255, 255, 255, "above the glyph"},
		{15, 55, 255, 255, 255, "left of the glyph"},
	}
	for _, ck := range checks {
		if got := px(img, ck.x, ck.y); !near(got, ck.r, ck.g, ck.b, 8) {
			t.Errorf("%s at (%d,%d): got %v", ck.what, ck.x, ck.y, got)
		}
	}

	// Global alpha applies to the glyph as a whole (layers do not show
	// through each other).
	c, img = whiteCanvas(120, 110)
	c.SetGlobalAlpha(0.5)
	DrawText(c, glyphRun(t, f, 100, "B"), geom.Pt(10, 90), magenta)
	if got := px(img, 80, 55); !near(got, 127, 127, 255, 6) {
		t.Errorf("B right half at alpha 0.5: got %v, want 50%% blue over white", got)
	}
	if got := px(img, 40, 55); !near(got, 127, 255, 127, 6) {
		t.Errorf("B left half at alpha 0.5: got %v", got)
	}
}

func TestCOLRv1Draw(t *testing.T) {
	_, f := loadTestFont(t, "colrv1.ttf")
	for _, r := range "ABCDEFGHI" {
		g, _ := f.GlyphIndex(r)
		if !IsColorGlyph(f, g) {
			t.Errorf("%c not a color glyph", r)
		}
	}
	gX, _ := f.GlyphIndex('X')
	if IsColorGlyph(f, gX) {
		t.Error("X is a color glyph")
	}
	draw := func(s string) *image.RGBA {
		c, img := whiteCanvas(120, 110)
		DrawText(c, glyphRun(t, f, 100, s), geom.Pt(10, 90), magenta)
		return img
	}
	// A: linear gradient red (x=20) → blue (x=100).
	for _, s := range []string{"A", "F"} {
		img := draw(s)
		prevR := 256
		for x := 22; x < 100; x += 8 {
			p := px(img, x, 55)
			if p.G > 10 || int(p.R)+int(p.B) < 240 || int(p.R) > prevR {
				t.Errorf("%s gradient at x=%d: %v (prev R %d)", s, x, p, prevR)
			}
			prevR = int(p.R)
		}
		if p := px(img, 22, 55); !near(p, 250, 0, 5, 12) {
			t.Errorf("%s left end %v", s, p)
		}
		if p := px(img, 98, 55); !near(p, 5, 0, 250, 12) {
			t.Errorf("%s right end %v", s, p)
		}
		if p := px(img, 60, 55); !near(p, 128, 0, 128, 16) {
			t.Errorf("%s middle %v", s, p)
		}
	}
	img := draw("B")
	if p := px(img, 40, 55); !near(p, 0, 255, 0, 8) {
		t.Errorf("B left %v", p)
	}
	if p := px(img, 80, 55); !near(p, 255, 0, 255, 8) {
		t.Errorf("B right (foreground) %v", p)
	}
	// E: src_in of a full red rectangle over a left-half backdrop.
	img = draw("E")
	if p := px(img, 40, 55); !near(p, 255, 0, 0, 8) {
		t.Errorf("E left %v", p)
	}
	if p := px(img, 80, 55); !near(p, 255, 255, 255, 8) {
		t.Errorf("E right %v (should be empty)", p)
	}
	img = draw("I")
	if p := px(img, 60, 55); !near(p, 0, 0, 255, 8) {
		t.Errorf("I %v", p)
	}
	// C (radial, reflect), D (rotated sweep), H (transform chain): colored
	// inside the glyph box, nothing outside.
	for _, s := range []string{"C", "D", "H"} {
		img := draw(s)
		colored := 0
		for y := 22; y < 88; y += 4 {
			for x := 22; x < 98; x += 4 {
				if p := px(img, x, y); !near(p, 255, 255, 255, 30) {
					colored++
				}
			}
		}
		if colored < 250 {
			t.Errorf("%s: only %d colored samples", s, colored)
		}
		if p := px(img, 5, 5); !near(p, 255, 255, 255, 0) {
			t.Errorf("%s: drew outside the glyph: %v", s, p)
		}
	}
	// D: sweep colors differ around the center
	img = draw("D")
	if a, b := px(img, 90, 55), px(img, 30, 55); near(a, b.R, b.G, b.B, 30) {
		t.Errorf("D sweep looks uniform: %v vs %v", a, b)
	}
	// G (cyclic graph) must terminate; it falls back to the outline.
	done := make(chan bool)
	go func() { draw("G"); done <- true }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cyclic COLR glyph hangs")
	}
	// Rotated canvas and mixed runs do not crash and keep order.
	c, _ := whiteCanvas(300, 300)
	c.Translate(150, 150)
	c.Rotate(0.5)
	DrawText(c, glyphRun(t, f, 60, "XAXBE"), geom.Pt(-100, 0), magenta)
	StrokeText(c, glyphRun(t, f, 60, "XAXBE"), geom.Pt(-100, 0), gfx.StrokeStyle{Width: 1}, magenta)
}

func TestCOLRGradientTextPaint(t *testing.T) {
	_, f := loadTestFont(t, "colrv0.ttf")
	lg := gfx.NewLinearGradient(0, 0, 120, 0)
	lg.AddColorStop(0, color.NRGBA{0, 0, 0, 255})
	lg.AddColorStop(1, color.NRGBA{0, 0, 0, 255})
	c, img := whiteCanvas(120, 110)
	DrawText(c, glyphRun(t, f, 100, "A"), geom.Pt(10, 90), lg)
	if p := px(img, 80, 55); !near(p, 0, 0, 0, 8) {
		t.Errorf("foreground layer with gradient paint: %v", p)
	}
}

func notoDB(t *testing.T) (*FontDB, Face) {
	t.Helper()
	if _, err := os.Stat(notoColorEmojiPath); err != nil {
		t.Skip("NotoColorEmoji.ttf not installed")
	}
	db := NewFontDB()
	db.SetSystemFontDirs([]string{"/usr/share/fonts/truetype/noto"})
	f := db.Match([]string{"Noto Color Emoji"}, 400, StyleNormal, 100)
	if f.Family() != "Noto Color Emoji" {
		t.Fatalf("Match → %q", f.Family())
	}
	return db, f
}

func TestNotoColorEmojiFace(t *testing.T) {
	db, f := notoDB(t)
	if e := db.Match([]string{"emoji"}, 400, StyleNormal, 100); e.Family() != "Noto Color Emoji" {
		t.Errorf("emoji generic → %q", e.Family())
	}
	g, ok := f.GlyphIndex(0x1F600)
	if !ok || !IsColorGlyph(f, g) {
		t.Fatalf("U+1F600: glyph %d ok=%v color=%v", g, ok, IsColorGlyph(f, g))
	}
	if _, ok := f.GlyphIndex('A'); ok {
		t.Log("emoji font maps 'A'")
	}
	m := f.Metrics()
	if !(m.Ascent > 0.8 && m.Ascent < 1.1) || !(m.Descent > 0.1 && m.Descent < 0.4) {
		t.Errorf("metrics %+v", m)
	}
	if a := f.Advance(g); !(a > 1 && a < 1.5) {
		t.Errorf("advance %v", a)
	}
	start := time.Now()
	if p := f.GlyphPath(g); !p.Empty() {
		t.Log("bitmap glyph has an outline")
	}
	Glyphs{{Face: f, ID: g, Size: 20}}.Path(geom.Pt(0, 0))
	if time.Since(start) > time.Second {
		t.Error("GlyphPath slow")
	}
	// coverage drives fallback
	db.mu.Lock()
	var cov bool
	for _, e := range db.byKey[normKey("Noto Color Emoji")] {
		cov = cov || db.hasRune(e, 0x1F600)
	}
	db.mu.Unlock()
	if !cov {
		t.Error("coverage does not include U+1F600")
	}
}

func TestNotoColorEmojiDraw(t *testing.T) {
	_, f := notoDB(t)
	g, _ := f.GlyphIndex(0x1F600)
	for _, size := range []float64{20, 64} {
		w, h := int(size*3), int(size*2)
		c, img := whiteCanvas(w, h)
		ox, base := size, size*1.4
		DrawText(c, Glyphs{{Face: f, ID: g, Size: size}}, geom.Pt(ox, base), gfx.SolidRGBA(255, 0, 0, 255))
		yellow, red, outside := 0, 0, 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p := px(img, x, y)
				if near(p, 255, 255, 255, 0) {
					continue
				}
				fx, fy := float64(x), float64(y)
				if fx < ox-1 || fx > ox+size*1.3 || fy < base-size*1.05 || fy > base+size*0.3 {
					outside++
				}
				if p.R > 200 && p.G > 140 && p.B < 120 {
					yellow++
				}
				if p.R > 200 && p.G < 60 && p.B < 60 {
					red++
				}
			}
		}
		area := size * size
		if float64(yellow) < 0.3*area {
			t.Errorf("size %v: only %d yellow pixels", size, yellow)
		}
		if float64(red) > 0.02*area {
			t.Errorf("size %v: %d red pixels (text color applied to emoji?)", size, red)
		}
		if outside > 0 {
			t.Errorf("size %v: %d pixels outside the expected box", size, outside)
		}
	}
	// Transformed canvas, global alpha and a mixed run with Latin text.
	c, _ := whiteCanvas(200, 200)
	c.Translate(100, 100)
	c.Rotate(0.3)
	c.SetGlobalAlpha(0.5)
	sans := goOnlyDB().Match([]string{"sans-serif"}, 400, StyleNormal, 100)
	gh, _ := sans.GlyphIndex('H')
	DrawText(c, Glyphs{{Face: sans, ID: gh, Size: 30}, {Face: f, ID: g, Size: 30, X: 25}}, geom.Pt(-50, 0), gfx.SolidRGBA(0, 0, 0, 255))
	StrokeText(c, Glyphs{{Face: f, ID: g, Size: 30}}, geom.Pt(0, 0), gfx.StrokeStyle{Width: 1}, gfx.SolidRGBA(0, 0, 0, 255))
}

// tableRange returns the offset and length of tag in a font file.
func tableRange(t *testing.T, data []byte, tag string) (int, int) {
	t.Helper()
	d, err := openDir(bytesReaderAt(data), int64(len(data)), 0)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := d.tables[tag]
	if !ok {
		t.Fatalf("no %s table", tag)
	}
	return int(r.off), int(r.length)
}

type bytesReaderAt []byte

func (b bytesReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off > int64(len(b)) {
		return 0, os.ErrInvalid
	}
	n := copy(p, b[off:])
	if n < len(p) {
		return n, os.ErrInvalid
	}
	return n, nil
}

func TestCorruptColorFonts(t *testing.T) {
	deadline := time.Now().Add(30 * time.Second)
	rng := rand.New(rand.NewSource(1))
	for _, name := range []string{"colrv0.ttf", "colrv1.ttf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, tag := range []string{"COLR", "CPAL"} {
			off, n := tableRange(t, data, tag)
			for i := 0; i < 300; i++ {
				m := append([]byte(nil), data...)
				switch i % 3 {
				case 0:
					m[off+rng.Intn(n)] = byte(rng.Intn(256))
				case 1:
					for k := 0; k < 4; k++ {
						m[off+rng.Intn(n)] ^= 1 << uint(rng.Intn(8))
					}
				case 2: // truncate the table by zeroing its tail
					cut := rng.Intn(n)
					clear(m[off+cut : off+n])
				}
				db := goOnlyDB()
				f, err := db.AddWebFont("T", m, WebFontDescriptor{})
				if err != nil {
					continue
				}
				c, _ := whiteCanvas(64, 64)
				var run Glyphs
				for gid := GlyphID(0); gid < 16; gid++ {
					IsColorGlyph(f, gid)
					run = append(run, Glyph{Face: f, ID: gid, Size: 12, X: float64(gid) * 4})
				}
				DrawText(c, run, geom.Pt(2, 40), magenta)
				if time.Now().After(deadline) {
					t.Fatal("corrupted COLR fonts: too slow")
				}
			}
		}
	}
}

func TestCorruptCBDT(t *testing.T) {
	data, err := os.ReadFile(notoColorEmojiPath)
	if err != nil {
		t.Skip("NotoColorEmoji.ttf not installed")
	}
	f, err := newSFNTFace(data, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := f.GlyphIndex(0x1F600)
	lc := f.rawTable("CBLC", maxCBLCBytes)
	dt := f.rawTable("CBDT", maxFontBytes)
	tab, err := otcolor.ParseCBDT(lc, dt)
	if err != nil {
		t.Fatal(err)
	}
	bm, ok := tab.Glyph(uint16(g), 20)
	if !ok {
		t.Fatal("no bitmap")
	}
	// locate the glyph's PNG inside CBDT to corrupt around it
	pngOff := 0
	for i := 0; i+len(bm.PNG) <= len(dt); i++ {
		if &dt[i] == &bm.PNG[0] {
			pngOff = i
			break
		}
	}
	rng := rand.New(rand.NewSource(2))
	deadline := time.Now().Add(30 * time.Second)
	for i := 0; i < 400; i++ {
		l := append([]byte(nil), lc...)
		lo, hi := max(pngOff-16, 0), min(pngOff+len(bm.PNG), len(dt))
		d := append([]byte(nil), dt[:hi]...)
		if i%2 == 0 {
			for k := 0; k < 3; k++ {
				l[rng.Intn(len(l))] = byte(rng.Intn(256))
			}
		} else {
			for k := 0; k < 8; k++ {
				d[lo+rng.Intn(hi-lo)] ^= byte(1 << uint(rng.Intn(8)))
			}
		}
		if i%7 == 0 {
			l = l[:rng.Intn(len(l))]
		}
		tb, err := otcolor.ParseCBDT(l, d)
		if err != nil {
			continue
		}
		for _, gid := range []uint16{uint16(g), uint16(g) + 1, 0, 1, 2} {
			if b, ok := tb.Glyph(gid, 20); ok {
				decodedBitmap(^uint64(0)-uint64(i), GlyphID(gid), b)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("corrupted CBDT: too slow")
		}
	}
	clearBitmapCache()
}

// TestColorGlyphCheckImage renders emoji next to Latin text for visual
// inspection when COLORGLYPH_PNG names an output file.
func TestColorGlyphCheckImage(t *testing.T) {
	out := os.Getenv("COLORGLYPH_PNG")
	if out == "" {
		t.Skip("set COLORGLYPH_PNG=/path/out.png to render the check image")
	}
	db := NewFontDB()
	emoji := db.Match([]string{"Noto Color Emoji"}, 400, StyleNormal, 100)
	sans := db.Match([]string{"DejaVu Sans"}, 400, StyleNormal, 100)
	_, v0 := loadTestFont(t, "colrv0.ttf")
	_, v1 := loadTestFont(t, "colrv1.ttf")
	c, img := whiteCanvas(760, 300)
	y := 30.0
	for _, size := range []float64{16, 32, 64} {
		x := 10.0
		var run Glyphs
		add := func(f Face, s string) {
			for _, r := range s {
				g, ok := f.GlyphIndex(r)
				if !ok {
					continue
				}
				adv := f.Advance(g) * size
				run = append(run, Glyph{Face: f, ID: g, Size: size, X: x - 10, Advance: adv})
				x += adv
			}
		}
		add(sans, "Hxg ")
		add(emoji, "\U0001F600\U0001F44D\u2764\U0001F680")
		add(sans, " Hxg ")
		add(v0, "AB")
		add(v1, "ABCDEH")
		DrawText(c, run, geom.Pt(10, y+size), gfx.SolidRGBA(0, 0, 0, 255))
		c.FillRect(geom.RectXYWH(0, y+size, 760, 0.5), gfx.SolidRGBA(0, 160, 255, 128))
		y += size*1.5 + 10
	}
	w, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err := png.Encode(w, img); err != nil {
		t.Fatal(err)
	}
}
