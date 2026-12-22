package otcolor

import (
	"encoding/binary"
	"errors"
	"image/color"
	"os"
	"testing"
	"time"

	"golang.org/x/image/font/sfnt"
)

const notoEmoji = "/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf"

// tables reads the table directory of a (non-collection) font file.
func tables(t testing.TB, data []byte) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	if len(data) < 12 {
		t.Fatal("short font")
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		r := data[12+16*i:]
		off := binary.BigEndian.Uint32(r[8:])
		l := binary.BigEndian.Uint32(r[12:])
		if int(off+l) <= len(data) {
			out[string(r[:4])] = data[off : off+l]
		}
	}
	return out
}

func readFont(t testing.TB, path string) map[string][]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("font not available: %v", err)
	}
	return tables(t, b)
}

func TestCPAL(t *testing.T) {
	tb := readFont(t, "../testdata/colrv0.ttf")
	p, err := ParseCPAL(tb["CPAL"])
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {0, 0, 0, 128}}
	if len(p.Palettes) != 1 || p.NumEntries != 4 {
		t.Fatalf("palettes %d entries %d", len(p.Palettes), p.NumEntries)
	}
	for i, w := range want {
		c, ok := p.Color(0, i)
		if !ok || c.R != w.R || c.G != w.G || c.B != w.B || (c.A != w.A && c.A != w.A-1) {
			t.Errorf("color %d = %v want %v", i, c, w)
		}
	}
	if _, ok := p.Color(0, 4); ok {
		t.Error("out of range color reported ok")
	}
	if _, ok := p.Color(1, 0); ok {
		t.Error("out of range palette reported ok")
	}
}

func TestCOLRv0(t *testing.T) {
	tb := readFont(t, "../testdata/colrv0.ttf")
	c, err := ParseCOLR(tb["COLR"])
	if err != nil {
		t.Fatal(err)
	}
	// glyph order: .notdef sqL sqR full A B C
	la := c.Layers(4)
	if len(la) != 2 || la[0] != (Layer{1, 0}) || la[1] != (Layer{2, ForegroundIndex}) {
		t.Errorf("A layers %v", la)
	}
	lb := c.Layers(5)
	if len(lb) != 2 || lb[0] != (Layer{3, 1}) || lb[1] != (Layer{2, 2}) {
		t.Errorf("B layers %v", lb)
	}
	if c.Has(6) || c.Layers(6) != nil {
		t.Error("C should not be a color glyph")
	}
	if c.HasV1(4) {
		t.Error("v0 table reports v1 glyph")
	}
}

func TestCOLRv1(t *testing.T) {
	tb := readFont(t, "../testdata/colrv1.ttf")
	c, err := ParseCOLR(tb["COLR"])
	if err != nil {
		t.Fatal(err)
	}
	// glyph order: .notdef sqL sqR full A B C D E F G H I X
	const A, B, C, D, E, F, G, H, I, X = 4, 5, 6, 7, 8, 9, 10, 11, 12, 13
	for _, g := range []uint16{A, B, C, D, E, F, G, H, I} {
		if !c.HasV1(g) {
			t.Errorf("glyph %d: no v1 paint", g)
		}
	}
	if c.Has(X) {
		t.Error("X is not a color glyph")
	}
	p, err := c.Paint(A)
	if err != nil {
		t.Fatal(err)
	}
	pg, ok := p.(*PaintGlyph)
	if !ok || pg.Glyph != 3 {
		t.Fatalf("A root %#v", p)
	}
	lin, ok := pg.Paint.(*PaintLinear)
	if !ok || lin.X0 != 100 || lin.X1 != 900 || lin.Y2 != 700 || len(lin.Line.Stops) != 2 ||
		lin.Line.Stops[1].Color.PaletteIndex != 2 || lin.Line.Stops[1].Offset != 1 {
		t.Fatalf("A gradient %#v", pg.Paint)
	}
	if box, ok := c.ClipBox(A); !ok || box != (Box{100, 0, 900, 700}) {
		t.Errorf("A clip box %v %v", box, ok)
	}
	if _, ok := c.ClipBox(B); ok {
		t.Error("B has no clip box")
	}

	p, _ = c.Paint(B)
	pl, ok := p.(*PaintLayers)
	if !ok || len(pl.Layers) != 2 {
		t.Fatalf("B %#v", p)
	}
	if s := pl.Layers[1].(*PaintGlyph).Paint.(*PaintSolid); s.Color.PaletteIndex != ForegroundIndex || s.Color.Alpha != 1 {
		t.Errorf("B layer 2 %#v", s)
	}

	p, _ = c.Paint(C)
	if r, ok := p.(*PaintGlyph).Paint.(*PaintRadial); !ok || r.R1 != 300 || r.Line.Extend != ExtendReflect {
		t.Errorf("C %#v", p.(*PaintGlyph).Paint)
	}
	p, _ = c.Paint(D)
	tr, ok := p.(*PaintGlyph).Paint.(*PaintTransform)
	if !ok {
		t.Fatalf("D %#v", p.(*PaintGlyph).Paint)
	}
	if sw, ok := tr.Paint.(*PaintSweep); !ok || sw.Start != 0 || sw.End != 360 || sw.CX != 500 {
		t.Errorf("D sweep %#v", tr.Paint)
	}
	// rotation by 30° around (500,350) keeps the center fixed
	cx := tr.M.XX*500 + tr.M.XY*350 + tr.M.DX
	cy := tr.M.YX*500 + tr.M.YY*350 + tr.M.DY
	if abs(cx-500) > 0.5 || abs(cy-350) > 0.5 || abs(tr.M.YX-0.5) > 1e-3 {
		t.Errorf("D transform %+v", tr.M)
	}
	p, _ = c.Paint(E)
	if pc, ok := p.(*PaintComposite); !ok || pc.Mode != CompositeSrcIn || pc.Backdrop.(*PaintGlyph).Glyph != 1 {
		t.Errorf("E %#v", p)
	}
	p, _ = c.Paint(F)
	if cg, ok := p.(*PaintTransform).Paint.(*PaintColrGlyph); !ok || cg.Glyph != A || cg.Clip == nil {
		t.Errorf("F %#v", p.(*PaintTransform).Paint)
	}
	if _, err := c.Paint(G); !errors.Is(err, ErrLimit) {
		t.Errorf("G (cycle) err = %v", err)
	}
	p, _ = c.Paint(H)
	n := 0
	Walk(p, func(Paint) bool { n++; return true })
	if n != 5 {
		t.Errorf("H nodes %d", n)
	}
	p, _ = c.Paint(I)
	if s, ok := p.(*PaintGlyph).Paint.(*PaintSolid); !ok || s.Color.PaletteIndex != 2 {
		t.Errorf("I %#v", p.(*PaintGlyph).Paint)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// ---- synthetic COLR v1 graphs ----

type wb struct{ b []byte }

func (w *wb) u8(v int)  { w.b = append(w.b, byte(v)) }
func (w *wb) u16(v int) { w.b = binary.BigEndian.AppendUint16(w.b, uint16(v)) }
func (w *wb) u24(v int) { w.b = append(w.b, byte(v>>16), byte(v>>8), byte(v)) }
func (w *wb) u32(v int) { w.b = binary.BigEndian.AppendUint32(w.b, uint32(v)) }

// colrV1 builds a COLR v1 table with one base glyph (gid 1) whose root
// paint is at paints[root] and a LayerList of the given paint indices.
// Each paint is raw bytes; offsets inside paints are relative to each
// paint as usual, so the builder lays them out in one block and lets the
// caller compute offsets via the returned positions.
func colrV1(baseList, layerList []byte) []byte {
	w := &wb{}
	w.u16(1)
	w.u16(0)
	w.u32(0)
	w.u32(0)
	w.u16(0)
	hdr := 34
	w.u32(hdr)                 // baseGlyphList
	w.u32(hdr + len(baseList)) // layerList
	w.u32(0)
	w.u32(0)
	w.u32(0)
	w.b = append(w.b, baseList...)
	w.b = append(w.b, layerList...)
	return w.b
}

// deepChain: base glyph 1 → PaintTranslate × depth → PaintSolid.
func deepChain(depth int) []byte {
	w := &wb{}
	w.u32(1)
	w.u16(1)
	w.u32(10) // paint offset from BaseGlyphList start
	for i := 0; i < depth; i++ {
		w.u8(14)
		w.u24(8) // child right after this 8-byte paint
		w.u16(1)
		w.u16(1)
	}
	w.u8(2)
	w.u16(0)
	w.u16(0x4000)
	return colrV1(w.b, nil)
}

func TestCOLRDepthLimit(t *testing.T) {
	c, err := ParseCOLR(deepChain(10))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := c.Paint(1); err != nil || p == nil {
		t.Fatalf("depth 10: %v %v", p, err)
	}
	c, _ = ParseCOLR(deepChain(200))
	if _, err := c.Paint(1); !errors.Is(err, ErrLimit) {
		t.Fatalf("depth 200: err %v", err)
	}
}

func TestCOLRNodeBudget(t *testing.T) {
	// P_i = ColrLayers(2 layers: L[2i], L[2i+1]) and both layers point at
	// P_{i+1}: 2^30 nodes when expanded.
	const levels = 30
	base := &wb{}
	base.u32(1)
	base.u16(1)
	base.u32(10)
	base.u8(1)
	base.u8(2)
	base.u32(0)
	// layer list: 2*levels offsets, then paints P_1..P_levels
	ll := &wb{}
	ll.u32(2 * levels)
	paintStart := 4 + 4*2*levels
	for i := 0; i < levels; i++ {
		off := paintStart + 6*i // P_{i+1}
		ll.u32(off)
		ll.u32(off)
	}
	for i := 1; i <= levels; i++ {
		if i == levels {
			ll.u8(2)
			ll.u16(0)
			ll.u16(0x4000)
			ll.u8(0)
			continue
		}
		ll.u8(1)
		ll.u8(2)
		ll.u32(2 * i)
	}
	c, err := ParseCOLR(colrV1(base.b, ll.b))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = c.Paint(1)
	if !errors.Is(err, ErrLimit) {
		t.Errorf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

// ---- CBLC/CBDT ----

var tinyPNG = func() []byte {
	// 8-byte signature + IHDR (13 bytes data) for a 3×2 image; contents
	// beyond the header are irrelevant to the table parser.
	b := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	b = binary.BigEndian.AppendUint32(b, 3)
	b = binary.BigEndian.AppendUint32(b, 2)
	b = append(b, 8, 6, 0, 0, 0, 0, 0, 0, 0)
	return b
}()

// buildCB builds CBLC/CBDT with one strike (ppem) containing glyphs
// first..first+n-1 using the given index and image formats.
func buildCB(ppem, indexFormat, imageFormat int, gids []int) (cblc, cbdt []byte) {
	dat := &wb{}
	dat.u16(3)
	dat.u16(0)
	var offs []int
	imgStart := len(dat.b)
	recLen := 0
	for _, g := range gids {
		offs = append(offs, len(dat.b)-imgStart)
		s := len(dat.b)
		switch imageFormat {
		case 17:
			dat.u8(2)                    // height
			dat.u8(3)                    // width
			dat.u8(1)                    // bearingX
			dat.u8(int(int8(-g)) & 0xff) // bearingY (encodes gid for the test)
			dat.u8(4)
		case 18:
			dat.u8(2)
			dat.u8(3)
			dat.u8(1)
			dat.u8(int(int8(-g)) & 0xff)
			dat.u8(4)
			dat.u8(0)
			dat.u8(0)
			dat.u8(0)
		}
		dat.u32(len(tinyPNG))
		dat.b = append(dat.b, tinyPNG...)
		recLen = len(dat.b) - s
	}
	offs = append(offs, len(dat.b)-imgStart)

	ist := &wb{}
	ist.u16(indexFormat)
	ist.u16(imageFormat)
	ist.u32(imgStart)
	first, last := gids[0], gids[len(gids)-1]
	switch indexFormat {
	case 1:
		for _, o := range offs {
			ist.u32(o)
		}
	case 3:
		for _, o := range offs {
			ist.u16(o)
		}
		if len(offs)%2 == 1 {
			ist.u16(0)
		}
	case 2, 5:
		ist.u32(recLen)
		ist.u8(2)
		ist.u8(3)
		ist.u8(1)
		ist.u8(0xF0) // bearingY -16
		ist.u8(4)
		ist.u8(0)
		ist.u8(0)
		ist.u8(0)
		if indexFormat == 5 {
			ist.u32(len(gids))
			for _, g := range gids {
				ist.u16(g)
			}
		}
	case 4:
		ist.u32(len(gids))
		for i, g := range gids {
			ist.u16(g)
			ist.u16(offs[i])
		}
		ist.u16(0)
		ist.u16(offs[len(gids)])
	}

	loc := &wb{}
	loc.u16(3)
	loc.u16(0)
	loc.u32(1)
	listOff := 8 + 48
	loc.u32(listOff)
	loc.u32(8 + len(ist.b))
	loc.u32(1)
	loc.u32(0)
	loc.b = append(loc.b, make([]byte, 24)...)
	loc.u16(first)
	loc.u16(last)
	loc.u8(ppem)
	loc.u8(ppem)
	loc.u8(32)
	loc.u8(1)
	// IndexSubtableList
	loc.u16(first)
	loc.u16(last)
	loc.u32(8)
	loc.b = append(loc.b, ist.b...)
	return loc.b, dat.b
}

func TestCBDTSynthetic(t *testing.T) {
	cases := []struct{ idx, img int }{{1, 17}, {1, 18}, {3, 17}, {4, 18}, {2, 19}, {5, 19}, {1, 19}}
	for _, tc := range cases {
		gids := []int{5, 6, 7}
		if tc.idx == 4 || tc.idx == 5 {
			gids = []int{5, 9, 12}
		}
		cblc, cbdt := buildCB(20, tc.idx, tc.img, gids)
		tab, err := ParseCBDT(cblc, cbdt)
		if err != nil {
			t.Fatalf("%v: %v", tc, err)
		}
		for _, g := range gids {
			bm, ok := tab.Glyph(uint16(g), 12)
			if tc.img == 19 && tc.idx == 1 {
				if ok {
					t.Errorf("%v: format 19 without CBLC metrics accepted", tc)
				}
				continue
			}
			if !ok {
				t.Fatalf("%v: glyph %d missing", tc, g)
			}
			wantBY := -g
			if tc.img == 19 {
				wantBY = -16
			}
			if bm.PPEM != 20 || bm.Width != 3 || bm.Height != 2 || bm.BearingX != 1 || bm.BearingY != wantBY || bm.Advance != 4 || len(bm.PNG) != len(tinyPNG) {
				t.Errorf("%v: glyph %d = %+v", tc, g, bm)
			}
		}
		if _, ok := tab.Glyph(8, 12); ok && (tc.idx == 4 || tc.idx == 5) {
			t.Errorf("%v: glyph 8 should be missing", tc)
		}
		if _, ok := tab.Glyph(100, 12); ok {
			t.Errorf("%v: glyph 100 should be missing", tc)
		}
	}
}

func TestPickOrder(t *testing.T) {
	sizes := []int{20, 109, 64, 32}
	got := pickOrder(sizes, 40)
	want := []int{2, 1, 3, 0} // 64, 109, 32, 20
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v want %v", got, want)
		}
	}
	got = pickOrder(sizes, 200)
	if got[0] != 1 {
		t.Fatalf("largest first for big ppem: %v", got)
	}
}

func notoTables(t testing.TB) (map[string][]byte, uint16) {
	b, err := os.ReadFile(notoEmoji)
	if err != nil {
		t.Skip("NotoColorEmoji not installed")
	}
	f, err := sfnt.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	g, err := f.GlyphIndex(nil, 0x1F600)
	if err != nil || g == 0 {
		t.Fatal("no glyph for U+1F600")
	}
	return tables(t, b), uint16(g)
}

func TestCBDTNoto(t *testing.T) {
	tb, g := notoTables(t)
	tab, err := ParseCBDT(tb["CBLC"], tb["CBDT"])
	if err != nil {
		t.Fatal(err)
	}
	if s := tab.Strikes(); len(s) != 1 || s[0] != 109 {
		t.Logf("strikes %v", s)
	}
	bm, ok := tab.Glyph(g, 20)
	if !ok {
		t.Fatal("no bitmap for U+1F600")
	}
	w, h, ok := PNGSize(bm.PNG)
	if !ok || w != bm.Width || h != bm.Height || bm.PPEM < 64 || bm.Advance <= 0 || bm.BearingY <= 0 {
		t.Errorf("bitmap %dx%d metrics %+v", w, h, Bitmap{Width: bm.Width, Height: bm.Height, BearingX: bm.BearingX, BearingY: bm.BearingY, Advance: bm.Advance, PPEM: bm.PPEM})
	}
	if !tab.Has(g) || tab.Has(0xFFFF) {
		t.Error("Has")
	}
}

// ---- sbix ----

func buildSbix(numGlyphs int, ppem int, glyphs map[int][]byte) []byte {
	w := &wb{}
	w.u16(1)
	w.u16(1)
	w.u32(1)
	w.u32(12)
	// strike at 12
	s := &wb{}
	s.u16(ppem)
	s.u16(72)
	dataStart := 4 + 4*(numGlyphs+1)
	off := dataStart
	var body []byte
	for g := 0; g <= numGlyphs; g++ {
		s.u32(off)
		if d, ok := glyphs[g]; ok && g < numGlyphs {
			off += len(d)
			body = append(body, d...)
		}
	}
	s.b = append(s.b, body...)
	return append(w.b, s.b...)
}

func sbixGlyph(ox, oy int, typ string, data []byte) []byte {
	w := &wb{}
	w.u16(ox)
	w.u16(oy)
	w.b = append(w.b, typ...)
	return append(w.b, data...)
}

func TestSbix(t *testing.T) {
	dupe := func(g int) []byte { return []byte{byte(g >> 8), byte(g)} }
	tab, err := ParseSbix(buildSbix(6, 40, map[int][]byte{
		1: sbixGlyph(2, 0xFFFE, "png ", tinyPNG),
		2: sbixGlyph(0, 0, "dupe", dupe(1)),
		3: sbixGlyph(0, 0, "dupe", dupe(4)),
		4: sbixGlyph(0, 0, "dupe", dupe(3)), // dupe cycle
		5: sbixGlyph(0, 0, "jpg ", []byte{1, 2, 3}),
	}), 6)
	if err != nil {
		t.Fatal(err)
	}
	bm, ok := tab.Glyph(1, 30)
	if !ok || bm.Width != 3 || bm.Height != 2 || bm.BearingX != 2 || bm.BearingY != 0 || bm.PPEM != 40 {
		t.Errorf("glyph 1: %+v %v", bm, ok)
	}
	if bm2, ok := tab.Glyph(2, 30); !ok || bm2.BearingX != 2 {
		t.Errorf("dupe: %+v %v", bm2, ok)
	}
	for _, g := range []uint16{0, 3, 4, 5, 6, 100} {
		if tab.Has(g) {
			t.Errorf("glyph %d should have no bitmap", g)
		}
	}
}

// ---- corruption ----

func mutateAll(t *testing.T, b []byte, fn func([]byte)) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for i := 0; i < len(b); i++ {
		for _, v := range []byte{0, 0xFF, b[i] ^ 0x80, b[i] + 1} {
			m := append([]byte(nil), b...)
			m[i] = v
			fn(m)
		}
		fn(b[:i])
		if time.Now().After(deadline) {
			t.Fatal("corruption sweep too slow")
		}
	}
}

func exerciseCOLR(b []byte) {
	c, err := ParseCOLR(b)
	if err != nil {
		return
	}
	for g := uint16(0); g < 20; g++ {
		c.Layers(g)
		c.ClipBox(g)
		if p, _ := c.Paint(g); p != nil {
			Walk(p, func(Paint) bool { return true })
		}
	}
}

func TestCorruptCOLR(t *testing.T) {
	for _, f := range []string{"../testdata/colrv0.ttf", "../testdata/colrv1.ttf"} {
		tb := readFont(t, f)
		mutateAll(t, tb["COLR"], exerciseCOLR)
		mutateAll(t, tb["CPAL"], func(b []byte) {
			if p, err := ParseCPAL(b); err == nil {
				p.Color(0, 1)
			}
		})
	}
}

func TestCorruptCBDT(t *testing.T) {
	cblc, cbdt := buildCB(20, 4, 18, []int{5, 9, 12})
	ex := func(cblc, cbdt []byte) {
		if tab, err := ParseCBDT(cblc, cbdt); err == nil {
			for g := uint16(0); g < 16; g++ {
				tab.Glyph(g, 16)
			}
		}
	}
	mutateAll(t, cblc, func(b []byte) { ex(b, cbdt) })
	mutateAll(t, cbdt, func(b []byte) { ex(cblc, b) })
}
