package otvar

import (
	"testing"
	"time"
)

var fuzzCoords = [][]float64{nil, {1, 0}, {-1, -1}, {0.3, 0.7}, {0.5, 0}, {0.75, 1}}

// exercise runs every public operation of a font over all glyphs.
func exercise(f *Font) {
	if f == nil {
		return
	}
	f.Axes()
	f.NamedInstances()
	f.Normalize([]float64{0, 1000, -5})
	n := f.numGlyphs
	if n > 64 {
		n = 64
	}
	for _, c := range fuzzCoords {
		for gid := 0; gid < n; gid++ {
			if g, err := f.Glyph(uint16(gid), c); err == nil {
				g.Segments()
				g.Advance()
			}
			f.AdvanceWidth(uint16(gid), c)
		}
		f.MetricDelta(MetricXHeight, c)
		f.MetricDelta(MetricUnderlineSize, c)
	}
}

func seedTables(t testing.TB) []Tables {
	var out []Tables
	for _, n := range []string{"otvar_hvar.ttf", "otvar_nohvar.ttf"} {
		tb, err := TablesFromFont(readFile(t, n), 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tb)
	}
	return out
}

func FuzzGvar(f *testing.F) {
	seeds := seedTables(f)
	for _, tb := range seeds {
		f.Add(tb.Gvar, tb.Glyf)
		f.Add(tb.Gvar[:len(tb.Gvar)/2], tb.Glyf)
		f.Add(tb.Gvar, tb.Glyf[:len(tb.Glyf)/3])
	}
	base := seeds[1]
	f.Fuzz(func(t *testing.T, gvar, glyf []byte) {
		tb := base
		tb.Gvar, tb.Glyf = gvar, glyf
		font, err := Parse(tb)
		if err != nil {
			return
		}
		exercise(font)
	})
}

func FuzzFvarAvar(f *testing.F) {
	tb := seedTables(f)[0]
	f.Add(tb.Fvar, tb.Avar)
	f.Add(tb.Fvar[:20], tb.Avar[:10])
	f.Add(tb.Fvar, []byte{0, 2, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, fvar, avar []byte) {
		ParseFvar(fvar)
		x := tb
		x.Fvar, x.Avar = fvar, avar
		font, err := Parse(x)
		if err != nil {
			return
		}
		for _, u := range [][]float64{nil, {100, 75}, {900, 125, 3}, {-1e300, 1e300}} {
			for _, v := range font.Normalize(u) {
				if !(v >= -1 && v <= 1) {
					t.Fatalf("normalized %v out of range", v)
				}
			}
		}
		exercise(font)
	})
}

func FuzzItemVariationStore(f *testing.F) {
	tb := seedTables(f)[0]
	f.Add(tb.HVAR[20:], uint16(0), uint16(3))
	f.Add(tb.MVAR[12+3*8:], uint16(0), uint16(1))
	f.Add(tb.HVAR, uint16(0), uint16(0))
	f.Fuzz(func(t *testing.T, b []byte, outer, inner uint16) {
		if s, err := ParseItemVariationStore(b); err == nil {
			for _, c := range fuzzCoords {
				s.Delta(outer, inner, c)
				s.DeltaScalars(outer, inner, s.Scalars(c))
			}
		}
		if m, err := ParseDeltaSetIndexMap(b); err == nil {
			m.Map(uint32(outer)<<16 | uint32(inner))
		}
		x := tb
		x.HVAR, x.MVAR = b, b
		if font, err := Parse(x); err == nil {
			exercise(font)
		}
	})
}

// TestCorruptEveryByte truncates and corrupts every byte of the variation
// tables of the test fonts: no panics, bounded time.
func TestCorruptEveryByte(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	type field struct {
		name string
		get  func(*Tables) *[]byte
	}
	fields := []field{
		{"gvar", func(t *Tables) *[]byte { return &t.Gvar }},
		{"HVAR", func(t *Tables) *[]byte { return &t.HVAR }},
		{"fvar", func(t *Tables) *[]byte { return &t.Fvar }},
		{"avar", func(t *Tables) *[]byte { return &t.Avar }},
		{"MVAR", func(t *Tables) *[]byte { return &t.MVAR }},
		{"glyf", func(t *Tables) *[]byte { return &t.Glyf }},
		{"loca", func(t *Tables) *[]byte { return &t.Loca }},
	}
	var worst time.Duration
	for si, seed := range seedTables(t) {
		for _, fd := range fields {
			orig := *fd.get(&seed)
			if orig == nil {
				continue
			}
			for pos := 0; pos < len(orig); pos++ {
				for mode := 0; mode < 4; mode++ {
					var mut []byte
					switch mode {
					case 0:
						mut = orig[:pos]
					case 1:
						mut = append([]byte(nil), orig...)
						mut[pos] ^= 0xFF
					case 2:
						mut = append([]byte(nil), orig...)
						mut[pos] = 0x7F
					case 3:
						mut = append([]byte(nil), orig...)
						mut[pos]++
					}
					tb := seed
					*fd.get(&tb) = mut
					start := time.Now()
					font, err := Parse(tb)
					if err == nil {
						exercise(font)
					}
					if d := time.Since(start); d > worst {
						worst = d
					}
				}
			}
			_ = si
		}
	}
	if worst > 500*time.Millisecond {
		t.Errorf("slowest corrupted font took %v", worst)
	}
	t.Logf("slowest corrupted font: %v", worst)
}
