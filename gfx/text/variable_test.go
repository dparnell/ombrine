package text

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"browser/gfx/text/otvar"
)

// Test fonts and fontTools reference values come from
// testdata/gen_varfont.py (see there).

type varExpCase struct {
	User   map[string]float64 `json:"user"`
	Glyphs map[string]struct {
		GID     int          `json:"gid"`
		Advance float64      `json:"advance"`
		Points  [][2]float64 `json:"points"`
	} `json:"glyphs"`
	XHeight float64 `json:"xHeight"`
}

func loadVarExpected(t *testing.T) []varExpCase {
	t.Helper()
	b, err := os.ReadFile("testdata/otvar_expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		Cases []varExpCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	return e.Cases
}

func varTestFace(t *testing.T, file string) (*FontDB, Face) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	db := goOnlyDB()
	f, err := db.AddWebFont("VarTest", data, WebFontDescriptor{Weight: [2]int{100, 900}, Stretch: [2]int{75, 125}})
	if err != nil {
		t.Fatal(err)
	}
	return db, f
}

// pointBounds returns the em-space (y-down) bounds of font-unit points.
func pointBounds(pts [][2]float64) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x, y := p[0]/1000, -p[1]/1000
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	return
}

func TestVariableInstancesMatchFontTools(t *testing.T) {
	cases := loadVarExpected(t)
	for _, file := range []string{"otvar_hvar.ttf", "otvar_nohvar.ttf"} {
		_, face := varTestFace(t, file)
		for _, c := range cases {
			inst := Instance(face, []Variation{{"wght", c.User["wght"]}, {"wdth", c.User["wdth"]}})
			if c.User["wght"] == 400 && c.User["wdth"] == 100 {
				if inst != face {
					t.Errorf("default coords must return the face itself")
				}
			} else if inst.ID() == face.ID() {
				t.Errorf("%v: instance shares the face ID", c.User)
			}
			for name, eg := range c.Glyphs {
				g := GlyphID(eg.GID)
				if adv := inst.Advance(g); math.Abs(adv-eg.Advance/1000) > 1.01/1000 {
					t.Errorf("%s %v %s: advance %v, fontTools %v", file, c.User, name, adv*1000, eg.Advance)
				}
				if len(eg.Points) == 0 {
					continue
				}
				x0, y0, x1, y1 := pointBounds(eg.Points)
				b := inst.GlyphPath(g).Bounds()
				const tol = 1.01 / 1000
				if name != "O" && name != "B" && // curves: path bounds are tighter than control points
					(math.Abs(b.Min.X-x0) > tol || math.Abs(b.Min.Y-y0) > tol || math.Abs(b.Max.X-x1) > tol || math.Abs(b.Max.Y-y1) > tol) {
					t.Errorf("%s %v %s: bounds %+v, fontTools (%v,%v)-(%v,%v)", file, c.User, name, b, x0, y0, x1, y1)
				}
			}
			if m := inst.Metrics(); math.Abs(m.XHeight-c.XHeight/1000) > 1.01/1000 {
				t.Errorf("%s %v: x-height %v, fontTools %v", file, c.User, m.XHeight, c.XHeight/1000)
			}
		}
	}
}

func TestVariableDefaultInstanceUnchanged(t *testing.T) {
	_, face := varTestFace(t, "otvar_hvar.ttf")
	sf := face.(*sfntFace)
	if sf.normCoords() != nil {
		t.Error("default face has coords")
	}
	// The otvar loader at default coords agrees with the sfnt outline.
	vs := sf.varData()
	if vs == nil {
		t.Fatal("not variable")
	}
	for g := GlyphID(0); g < 8; g++ {
		want := sf.GlyphPath(g).Bounds()
		if _, err := vs.vf.Glyph(uint16(g), nil); err != nil {
			t.Fatal(err)
		}
		inst := Instance(face, []Variation{{"wght", 401}}).(*sfntFace)
		if inst == sf {
			t.Fatal("expected an instance")
		}
		got := inst.GlyphPath(g).Bounds()
		if math.Abs(got.Min.X-want.Min.X) > 0.002 || math.Abs(got.Max.X-want.Max.X) > 0.002 || math.Abs(got.Min.Y-want.Min.Y) > 0.002 || math.Abs(got.Max.Y-want.Max.Y) > 0.002 {
			t.Errorf("glyph %d: near-default instance bounds %+v vs default %+v", g, got, want)
		}
	}
}

func TestInstanceAPI(t *testing.T) {
	db, face := varTestFace(t, "otvar_hvar.ttf")
	a := Instance(face, []Variation{{"wght", 900}})
	b := Instance(face, []Variation{{"wght", 900}, {"zzzz", 3}})
	if a != b {
		t.Error("instances not cached / unknown axis not ignored")
	}
	if a.Weight() != 900 {
		t.Errorf("instance weight %d", a.Weight())
	}
	// clamping
	if Instance(face, []Variation{{"wght", 5000}}) != a {
		t.Error("value not clamped to axis max")
	}
	// on top of existing coords
	c := Instance(a, []Variation{{"wdth", 75}})
	cv := VariationCoords(c)
	if len(cv) != 2 || cv[0].Value != 900 || cv[1].Value != 75 {
		t.Errorf("coords %+v", cv)
	}
	if Instance(c, []Variation{{"wght", 400}, {"wdth", 100}}) != face {
		t.Error("back to default must return the root face")
	}
	nc := c.(*sfntFace).normCoords()
	if len(nc) != 2 || nc[0] != 1 || nc[1] != -1 {
		t.Errorf("normCoords %v", nc)
	}
	if c.(*sfntFace).varRoot() != face {
		t.Error("varRoot")
	}
	// non-variable faces are returned unchanged
	goFace := db.Match([]string{"Go"}, 400, StyleNormal, 100)
	if Instance(goFace, []Variation{{"wght", 700}}) != goFace {
		t.Error("non-variable matched face changed")
	}
	// matched face: every listed face instanced, wrappers preserved
	m := db.Match([]string{"VarTest", "Go"}, 400, StyleItalic, 100)
	mi := Instance(m, []Variation{{"wght", 900}})
	mf, ok := mi.(*MatchedFace)
	if !ok || mi == m {
		t.Fatalf("matched instance %T", mi)
	}
	if _, obl := syntheticFlags(mf.Primary()); !obl {
		t.Error("synthetic oblique lost")
	}
	if baseFace(mf.Primary()) != a {
		t.Error("primary not instanced")
	}
	if mf.Faces()[1] != m.(*MatchedFace).Faces()[1] {
		t.Error("static fallback face changed")
	}
	axes := VariationAxes(m)
	if len(axes) != 2 || axes[0].Tag != "wght" || axes[0].Min != 100 || axes[0].Max != 900 || axes[1].Tag != "wdth" {
		t.Errorf("axes %+v", axes)
	}
	if ni := NamedInstances(face); len(ni) != 3 || ni[0].Values[0].Value != 100 {
		t.Errorf("named instances %+v", ni)
	}
	if VariationAxes(goFace) != nil {
		t.Error("Go font reported axes")
	}
}

func TestWebFontVariableMatch(t *testing.T) {
	db, _ := varTestFace(t, "otvar_nohvar.ttf")
	f300 := db.Match([]string{"VarTest"}, 300, StyleNormal, 100)
	f700 := db.Match([]string{"VarTest"}, 700, StyleNormal, 100)
	if b, _ := syntheticFlags(f700); b {
		t.Error("synthetic bold on a variable font")
	}
	if baseFace(f300).ID() == baseFace(f700).ID() {
		t.Fatal("same face for 300 and 700")
	}
	gi, _ := f300.GlyphIndex('I')
	a3, a7 := f300.Advance(gi), f700.Advance(gi)
	if !(a7 > a3) {
		t.Errorf("advances 300=%v 700=%v", a3, a7)
	}
	w3, w7 := f300.GlyphPath(gi).Bounds(), f700.GlyphPath(gi).Bounds()
	if !(w7.Max.X-w7.Min.X > w3.Max.X-w3.Min.X+0.05) {
		t.Errorf("stem widths 300=%v 700=%v", w3.Max.X-w3.Min.X, w7.Max.X-w7.Min.X)
	}
	if f700.Weight() != 700 {
		t.Errorf("weight %d", f700.Weight())
	}
	// repeated matches reuse the instance
	if baseFace(db.Match([]string{"VarTest"}, 700, StyleNormal, 100)) != baseFace(f700) {
		t.Error("instance not reused")
	}
	// clamped to the descriptor range
	data, _ := os.ReadFile("testdata/otvar_hvar.ttf")
	if _, err := db.AddWebFont("Narrow", data, WebFontDescriptor{Weight: [2]int{300, 500}}); err != nil {
		t.Fatal(err)
	}
	n := db.Match([]string{"Narrow"}, 900, StyleNormal, 100)
	if baseFace(n).Weight() != 500 {
		t.Errorf("descriptor clamp: weight %d", baseFace(n).Weight())
	}
	if b, _ := syntheticFlags(n); !b {
		t.Error("descriptor max 500 should synthesize bold at 900")
	}
	// Shape with explicit variations
	gs := Shape(db.Match([]string{"VarTest"}, 400, StyleNormal, 100), 100, "I", ShapeOptions{})
	gs9 := Shape(Instance(db.Match([]string{"VarTest"}, 400, StyleNormal, 100), []Variation{{"wght", 900}}), 100, "I", ShapeOptions{})
	if len(gs) != 1 || len(gs9) != 1 || !(gs9.Width() > gs.Width()) {
		t.Errorf("shaped widths %v %v", gs.Width(), gs9.Width())
	}
}

func TestSystemVariableFontIndexing(t *testing.T) {
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	db := NewFontDB()
	db.SetSystemFontDirs([]string{dir})
	f := db.Match([]string{"Otvar Test"}, 700, StyleNormal, 87)
	if f.Family() != "Otvar Test" {
		t.Fatalf("family %q", f.Family())
	}
	if b, _ := syntheticFlags(f); b {
		t.Error("synthetic bold")
	}
	cv := VariationCoords(f)
	if len(cv) != 2 || cv[0].Value != 700 || cv[1].Value != 87 {
		t.Errorf("coords %+v", cv)
	}
	if f.Weight() != 700 || f.Stretch() != 87 {
		t.Errorf("weight/stretch %d %d", f.Weight(), f.Stretch())
	}
	// no ital/slnt axis: italic is synthesized
	it := db.Match([]string{"Otvar Test"}, 400, StyleItalic, 100)
	if _, obl := syntheticFlags(it); !obl {
		t.Error("italic not synthesized")
	}
	db.mu.Lock()
	var e *faceEntry
	for _, x := range db.byKey[normKey("Otvar Test")] {
		if x.path != "" && filepath.Base(x.path) == "otvar_hvar.ttf" {
			e = x
		}
	}
	db.mu.Unlock()
	if e == nil || e.weight != 100 || e.wmax != 900 || e.stretch != 75 || e.smax != 125 || e.vax == nil {
		t.Fatalf("entry %+v", e)
	}
}

func TestVarStyleAxes(t *testing.T) {
	ea := entryAxesFrom([]otvar.Axis{{Tag: "wght", Min: 100, Default: 400, Max: 900}, {Tag: "slnt", Min: -10, Max: 0}})
	e := &faceEntry{style: StyleNormal, vax: ea, weight: 100, wmax: 900}
	if !entryHasStyle(e, StyleOblique) || entryHasStyle(e, StyleItalic) || !entryHasStyle(e, StyleNormal) {
		t.Error("slnt axis styles")
	}
	e.vax = entryAxesFrom([]otvar.Axis{{Tag: "ital", Min: 0, Max: 1}})
	if !entryHasStyle(e, StyleItalic) || entryHasStyle(e, StyleOblique) {
		t.Error("ital axis styles")
	}
	// italic request prefers an entry with an ital axis over a static
	// upright one; oblique falls back to it too.
	static := &faceEntry{style: StyleNormal, weight: 400, wmax: 400, stretch: 100, smax: 100, seq: 1}
	vf := &faceEntry{style: StyleNormal, vax: e.vax, weight: 400, wmax: 400, stretch: 100, smax: 100, seq: 2}
	if matchInFamily([]*faceEntry{static, vf}, 400, StyleItalic, 100) != vf {
		t.Error("ital entry not preferred for italic")
	}
	if matchInFamily([]*faceEntry{static, vf}, 400, StyleOblique, 100) != vf {
		t.Error("ital entry not preferred for oblique")
	}
	if matchInFamily([]*faceEntry{static, vf}, 400, StyleNormal, 100) != static {
		t.Error("normal request")
	}
}

// TestVariableHostileTables corrupts the variation tables inside a full
// font and runs it through the face API: no panics.
func TestVariableHostileTables(t *testing.T) {
	data, err := os.ReadFile("testdata/otvar_nohvar.ttf")
	if err != nil {
		t.Fatal(err)
	}
	tb, err := otvar.TablesFromFont(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	off := func(b []byte) int { return int(uintptrDiff(data, b)) }
	for _, tab := range [][]byte{tb.Gvar, tb.Fvar, tb.Avar} {
		start := off(tab)
		step := 1
		if testing.Short() {
			step = 7
		}
		for pos := 0; pos < len(tab); pos += step {
			mut := append([]byte(nil), data...)
			mut[start+pos] ^= 0xA5
			face, err := newSFNTFace(mut, 0, nil)
			if err != nil {
				continue
			}
			for _, w := range []float64{100, 700, 900} {
				inst := Instance(face, []Variation{{"wght", w}, {"wdth", 80}})
				for g := GlyphID(0); g < 10; g++ {
					inst.GlyphPath(g)
					inst.Advance(g)
				}
				inst.Metrics()
			}
		}
	}
}

// uintptrDiff returns the offset of sub-slice b within data.
func uintptrDiff(data, b []byte) int {
	for i := 0; i+len(b) <= len(data); i++ {
		if &data[i] == &b[0] {
			return i
		}
	}
	return 0
}

// FuzzVariableFace runs arbitrary (variable) font data through instancing,
// outlines, advances and metrics.
func FuzzVariableFace(f *testing.F) {
	for _, n := range []string{"otvar_hvar.ttf", "otvar_nohvar.ttf"} {
		data, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, 700.0)
		f.Add(data[:len(data)*3/4], 100.0)
	}
	f.Fuzz(func(t *testing.T, data []byte, w float64) {
		face, err := newSFNTFace(data, 0, nil)
		if err != nil {
			return
		}
		VariationAxes(face)
		NamedInstances(face)
		for _, vars := range [][]Variation{{{"wght", w}}, {{"wght", 900}, {"wdth", 75}}, {{"wdth", w}}} {
			inst := Instance(face, vars)
			inst.Metrics()
			for g := GlyphID(0); g < 16; g++ {
				inst.GlyphPath(g)
				inst.Advance(g)
			}
		}
	})
}
