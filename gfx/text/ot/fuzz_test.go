package ot

import (
	"encoding/binary"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeFuncs maps every character to glyph (r & 0xFF)+1 with unit advances.
type fakeFuncs struct{}

func (fakeFuncs) NominalGlyph(r rune) (uint16, bool) { return uint16(r&0xFF) + 1, true }
func (fakeFuncs) Advance(g uint16) float64           { return 500 }

// identity maps characters to their code point (BMP) for reordering tests.
type identity struct{}

func (identity) NominalGlyph(r rune) (uint16, bool) { return uint16(r), true }
func (identity) Advance(g uint16) float64           { return 500 }

var multiScript = "Hello ffi AVA مرحبا لا हिन्दी र्कि রবীন্দ্র தொ สวัสดี น้ำ ក្រុម မြန်မာ 한국어 שָׁלוֹם 😀👍🏽 e\u0301\u0302\u0303"

func shapeAll(f *Font, ff FontFuncs, s string) error {
	for _, rtl := range []bool{false, true} {
		b := &Buffer{}
		for i, r := range s {
			b.AddRune(r, i)
		}
		if err := f.Shape(ff, b, Params{RTL: rtl}); err != nil && strings.Contains(err.Error(), "panic") {
			return err
		}
		checkClusters(b, rtl)
	}
	return nil
}

func checkClusters(b *Buffer, rtl bool) bool {
	for i := 1; i < len(b.Info); i++ {
		a, c := b.Info[i-1].Cluster, b.Info[i].Cluster
		if (!rtl && c < a) || (rtl && c > a) {
			return false
		}
	}
	return true
}

// gsubBuilder assembles synthetic GSUB/GPOS tables for hostile tests.
func be16(v ...int) []byte {
	b := make([]byte, 2*len(v))
	for i, x := range v {
		binary.BigEndian.PutUint16(b[2*i:], uint16(x))
	}
	return b
}

// layoutTable builds a table with DFLT script, one feature (tag) and the
// given lookups (each a full Lookup table).
func buildLayout(tag string, lookups [][]byte) []byte {
	// header(10) | ScriptList | FeatureList | LookupList
	script := append(be16(1), []byte("DFLT")...)
	script = append(script, be16(8)...)               // script offset from ScriptList
	script = append(script, be16(4, 0)...)            // Script: defaultLangSys=4, langSysCount=0
	script = append(script, be16(0, 0xFFFF, 1, 0)...) // LangSys: lookupOrder, reqFeature, count=1, feature 0
	feat := append(be16(1), []byte(tag)...)
	feat = append(feat, be16(8)...)
	nl := len(lookups)
	fl := be16(0, nl)
	for i := 0; i < nl; i++ {
		fl = append(fl, be16(i)...)
	}
	feat = append(feat, fl...)
	ll := be16(nl)
	off := 2 + 2*nl
	var body []byte
	for _, l := range lookups {
		ll = append(ll, be16(off+len(body))...)
		body = append(body, l...)
	}
	ll = append(ll, body...)
	h := be16(1, 0, 10, 10+len(script), 10+len(script)+len(feat))
	out := append(h, script...)
	out = append(out, feat...)
	return append(out, ll...)
}

func lookupTable(typ int, subtables ...[]byte) []byte {
	b := be16(typ, 0, len(subtables))
	off := 6 + 2*len(subtables)
	var body []byte
	for _, s := range subtables {
		b = append(b, be16(off+len(body))...)
		body = append(body, s...)
	}
	return append(b, body...)
}

// TestRecursiveContextBounded: a chaining context lookup that recursively
// applies itself and a multiple substitution doubling glyphs must stop
// within the budget (no exponential blowup or unbounded growth).
func TestRecursiveContextBounded(t *testing.T) {
	g := uint16('a'&0xFF) + 1
	// lookup 0: ChainContextSubst format 3: input = [cov{g}, cov{g}], records (0→0),(1→1),(0→0)
	cov := be16(1, 1, int(g))
	sub := be16(3, 0, 2) // format 3, backtrack 0, input count 2
	// offsets: header fields: format(2) bc(2) ic(2) inCov[2](4) lc(2) nrec(2) recs(12)
	covOff := 2 + 2 + 2 + 4 + 2 + 2 + 12
	sub = append(sub, be16(covOff, covOff)...)
	sub = append(sub, be16(0, 3)...)
	sub = append(sub, be16(0, 0, 1, 1, 0, 0)...)
	sub = append(sub, cov...)
	// lookup 1: MultipleSubst g -> g g g
	ms := be16(1, 8, 1, 14)
	ms = append(ms, be16(1, 1, int(g))...)
	ms = append(ms, be16(3, int(g), int(g), int(g))...)
	gsub := buildLayout("ccmp", [][]byte{lookupTable(6, sub), lookupTable(2, ms)})
	f := New(nil, gsub, nil)
	b := &Buffer{}
	for i := 0; i < 200; i++ {
		b.AddRune('a', i)
	}
	start := time.Now()
	err := f.Shape(fakeFuncs{}, b, Params{Script: "Latn"})
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
	if err != nil && strings.Contains(err.Error(), "panic") {
		t.Fatal(err)
	}
	if len(b.Info) > 200*maxLenFactor+minMaxLen {
		t.Fatalf("buffer grew to %d", len(b.Info))
	}
	t.Logf("len %d, err %v", len(b.Info), err)
}

func realTables(t testing.TB, path string) (gdef, gsub, gpos []byte) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("font not installed")
	}
	return rawTable(data, 0, "GDEF"), rawTable(data, 0, "GSUB"), rawTable(data, 0, "GPOS")
}

// TestCorruptTables flips random bytes of real layout tables and shapes
// multi-script text: no panics, bounded time, monotonic clusters.
func TestCorruptTables(t *testing.T) {
	gdef, gsub, gpos := realTables(t, "/usr/share/fonts/truetype/freefont/FreeSerif.ttf")
	rng := rand.New(rand.NewSource(1))
	iters := 300
	if testing.Short() {
		iters = 40
	}
	var worst time.Duration
	for it := 0; it < iters; it++ {
		cd := append([]byte(nil), gdef...)
		cs := append([]byte(nil), gsub...)
		cp := append([]byte(nil), gpos...)
		for _, b := range [][]byte{cd, cs, cp} {
			for k := 0; k < 1+rng.Intn(20) && len(b) > 0; k++ {
				p := rng.Intn(len(b))
				if rng.Intn(4) == 0 {
					p = rng.Intn(min(len(b), 512)) // headers and lists
				}
				b[p] = byte(rng.Intn(256))
			}
		}
		f := New(cd, cs, cp)
		start := time.Now()
		if err := shapeAll(f, fakeFuncs{}, multiScript); err != nil {
			t.Fatalf("iteration %d: %v", it, err)
		}
		if d := time.Since(start); d > worst {
			worst = d
		}
	}
	if worst > 2*time.Second {
		t.Errorf("slowest corrupted shaping took %v", worst)
	}
	t.Logf("slowest: %v", worst)
}

// TestTruncatedTables shapes with every prefix length class of real tables.
func TestTruncatedTables(t *testing.T) {
	gdef, gsub, gpos := realTables(t, "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf")
	for _, n := range []int{0, 1, 2, 4, 6, 8, 10, 12, 16, 32, 64, 100, 257, 1000, 4096, 20000} {
		f := New(gdef[:min(n, len(gdef))], gsub[:min(n, len(gsub))], gpos[:min(n, len(gpos))])
		if err := shapeAll(f, fakeFuncs{}, multiScript); err != nil {
			t.Fatalf("prefix %d: %v", n, err)
		}
	}
}

// FuzzLayoutTables fuzzes GDEF/GSUB/GPOS parsing and application.
func FuzzLayoutTables(f *testing.F) {
	g := uint16('a'&0xFF) + 1
	f.Add([]byte{}, buildLayout("liga", [][]byte{lookupTable(1, append(be16(1, 6, 5), be16(1, 1, int(g))...))}), []byte{})
	f.Add([]byte{0, 1, 0, 0}, buildLayout("ccmp", [][]byte{lookupTable(4, be16(1, 8, 1, 14, 1, 1, int(g), 1, 4, 99, 2, int(g)))}), buildLayout("kern", [][]byte{lookupTable(2, be16(1, 0, 0))}))
	if data, err := os.ReadFile("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"); err == nil {
		cut := func(b []byte) []byte { return b[:min(len(b), 3000)] }
		f.Add(cut(rawTable(data, 0, "GDEF")), cut(rawTable(data, 0, "GSUB")), cut(rawTable(data, 0, "GPOS")))
	}
	f.Fuzz(func(t *testing.T, gdef, gsub, gpos []byte) {
		ft := New(gdef, gsub, gpos)
		if err := shapeAll(ft, fakeFuncs{}, "aab ffi مرحبا हिन्दी ក្រុម"); err != nil {
			t.Fatal(err)
		}
	})
}

// ---- reordering without font support (identity cmap, no GSUB) ----

func reorderOf(s string, script Script) string {
	f := New(nil, nil, nil)
	b := &Buffer{}
	for i, r := range s {
		b.AddRune(r, i)
	}
	f.Shape(identity{}, b, Params{Script: script})
	var rs []rune
	for _, g := range b.Info {
		rs = append(rs, rune(g.Glyph))
	}
	return string(rs)
}

func TestReorderingNoFont(t *testing.T) {
	cases := []struct {
		in     string
		script Script
		want   string
	}{
		{"\u0915\u093F", "Deva", "\u093F\u0915"},                         // pre-base matra
		{"\u0915\u094D\u0937\u093F", "Deva", "\u0915\u094D\u093F\u0937"}, // no half form: matra after the explicit halant
		{"\u0995\u09CB", "Beng", "\u09C7\u0995\u09BE"},                   // split vowel o
		{"\u0B9F\u0BCA", "Taml", "\u0BC6\u0B9F\u0BBE"},                   // Tamil split vowel
		{"\u093F", "Deva", "\u093F\u25CC"},                               // dotted circle for a lone matra
		{"\u1780\u17D2\u179A\u17BB", "Khmr", "\u17D2\u179A\u1780\u17BB"}, // coeng ro to front
		{"\u1780\u17C1", "Khmr", "\u17C1\u1780"},                         // pre-base vowel
		{"\u1780\u17C4", "Khmr", "\u17C1\u1780\u17C4"},                   // split vowel
		{"\u1019\u103C", "Mymr", "\u103C\u1019"},                         // medial ra pre-base
		{"\u1019\u1031", "Mymr", "\u1031\u1019"},                         // vowel e pre-base
		{"\u0E19\u0E49\u0E33", "Thai", "\u0E19\u0E4D\u0E49\u0E32"},       // sara am
		{"\u1112\u1161\u11AB", "Hang", "\uD55C"},                         // jamo composition
	}
	for _, c := range cases {
		if got := reorderOf(c.in, c.script); got != c.want {
			t.Errorf("%s %q: got %+q want %+q", c.script, c.in, got, c.want)
		}
	}
}
