package otvar

import "math"

// Tables holds the raw bytes of the tables used for variations. Only Fvar
// is required; missing or malformed optional tables disable the features
// that need them.
type Tables struct {
	Fvar, Avar             []byte
	Gvar, Glyf, Loca       []byte
	Head, Maxp, Hhea, Hmtx []byte
	HVAR, MVAR             []byte
}

// Font is the parsed, immutable variation data of one font. It is safe for
// concurrent use.
type Font struct {
	axes      []Axis
	instances []NamedInstance
	avar      *avar

	hvar    *ItemVariationStore
	hvarMap *DeltaSetIndexMap

	mvar     *ItemVariationStore
	mvarRecs map[string][2]uint16

	gvar        *gvarTable
	glyf, loca  []byte
	locaLong    bool
	numGlyphs   int
	hmtx        []byte
	numHMetrics int
}

// Parse parses the variation tables of a font. It fails only if fvar is
// missing or malformed.
func Parse(t Tables) (*Font, error) { return parse(t, true) }

func parse(t Tables, needFvar bool) (f *Font, err error) {
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			f, err = nil, errBad
		}
	}()
	axes, inst, err := ParseFvar(t.Fvar)
	if err != nil {
		if needFvar {
			return nil, err
		}
		axes, inst = nil, nil
	}
	f = &Font{axes: axes, instances: inst}
	if t.Avar != nil {
		f.avar, _ = parseAvar(t.Avar, len(axes))
	}
	// glyph metrics
	if len(t.Maxp) >= 6 {
		f.numGlyphs = int(be16(t.Maxp, 4))
	}
	if len(t.Hhea) >= 36 {
		nh := int(be16(t.Hhea, 34))
		if nh > f.numGlyphs {
			nh = f.numGlyphs
		}
		if nh > 0 && has(t.Hmtx, 0, 4*nh+2*(f.numGlyphs-nh)) {
			f.hmtx, f.numHMetrics = t.Hmtx, nh
		}
	}
	// glyf/loca
	if len(t.Head) >= 54 && t.Glyf != nil && f.numGlyphs > 0 {
		f.locaLong = be16(t.Head, 50) != 0
		sz := 2
		if f.locaLong {
			sz = 4
		}
		if has(t.Loca, 0, (f.numGlyphs+1)*sz) {
			f.glyf, f.loca = t.Glyf, t.Loca
		}
	}
	if t.Gvar != nil && f.loca != nil {
		f.gvar, _ = parseGvar(t.Gvar, len(axes))
	}
	if len(t.HVAR) >= 20 && be16(t.HVAR, 0) == 1 {
		if s, err := ParseItemVariationStore(sub(t.HVAR, int(be32(t.HVAR, 4)))); err == nil {
			f.hvar = s
			if mo := int(be32(t.HVAR, 8)); mo != 0 {
				if m, err := ParseDeltaSetIndexMap(sub(t.HVAR, mo)); err == nil {
					f.hvarMap = m
				} else {
					f.hvar = nil
				}
			}
		}
	}
	if len(t.MVAR) >= 12 && be16(t.MVAR, 0) == 1 {
		recSize := int(be16(t.MVAR, 6))
		n := int(be16(t.MVAR, 8))
		so := int(be16(t.MVAR, 10))
		if so != 0 && recSize >= 8 && has(t.MVAR, 12, n*recSize) {
			if s, err := ParseItemVariationStore(sub(t.MVAR, so)); err == nil {
				f.mvar = s
				f.mvarRecs = make(map[string][2]uint16, n)
				for i := 0; i < n; i++ {
					o := 12 + i*recSize
					f.mvarRecs[string(t.MVAR[o:o+4])] = [2]uint16{be16(t.MVAR, o+4), be16(t.MVAR, o+6)}
				}
			}
		}
	}
	return f, nil
}

// Axes returns the variation axes (do not modify).
func (f *Font) Axes() []Axis { return f.axes }

// NamedInstances returns the named instances (do not modify).
func (f *Font) NamedInstances() []NamedInstance { return f.instances }

// AxisIndex returns the index of the axis with the given tag, or -1.
func (f *Font) AxisIndex(tag string) int {
	for i, a := range f.axes {
		if a.Tag == tag {
			return i
		}
	}
	return -1
}

// HasHVAR reports whether advance deltas come from HVAR.
func (f *Font) HasHVAR() bool { return f.hvar != nil }

// HasGlyphVariations reports whether gvar and glyf are usable.
func (f *Font) HasGlyphVariations() bool { return f.gvar != nil }

// HasMVAR reports whether metric deltas are available.
func (f *Font) HasMVAR() bool { return f.mvar != nil }

// Normalize maps user coordinates (one per axis, in fvar order; missing
// entries or NaN mean the axis default) to normalized coordinates:
// default normalization, F2Dot14 quantization, avar segment maps (and
// avar v2 deltas), quantized again.
func (f *Font) Normalize(user []float64) (out []float64) {
	out = make([]float64, len(f.axes))
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			clear(out)
		}
	}()
	for i, a := range f.axes {
		v := a.Default
		if i < len(user) && !math.IsNaN(user[i]) {
			v = user[i]
		}
		out[i] = quantize(normalizeDefault(a, v))
	}
	if f.avar == nil {
		return out
	}
	for i, m := range f.avar.maps {
		if m != nil {
			out[i] = quantize(clamp(m.apply(out[i]), -1, 1))
		}
	}
	if f.avar.store != nil {
		v1 := append([]float64(nil), out...)
		for i := range out {
			outer, inner := f.avar.idxMap.Map(uint32(i))
			d := f.avar.store.Delta(outer, inner, v1)
			out[i] = clamp(quantize(v1[i]+math.Round(d)/16384), -1, 1)
		}
	}
	return out
}

// IsDefault reports whether all normalized coords are zero.
func IsDefault(coords []float64) bool {
	for _, c := range coords {
		if c != 0 {
			return false
		}
	}
	return true
}

// AdvanceWidth returns the advance of gid in font units at the normalized
// coords: the hmtx advance plus the HVAR delta, or the phantom-point delta
// from gvar when there is no HVAR. ok=false means no variation data
// applies (the caller should use its default advance).
func (f *Font) AdvanceWidth(gid uint16, coords []float64) (adv float64, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			adv, ok = 0, false
		}
	}()
	if f.hmtx == nil || int(gid) >= f.numGlyphs {
		return 0, false
	}
	a, _ := f.hMetric(int(gid))
	if f.hvar != nil {
		outer, inner := f.hvarMap.Map(uint32(gid))
		return a + f.hvar.Delta(outer, inner, coords), true
	}
	if f.gvar != nil {
		st := &loadState{budget: glyphWorkBudget}
		g, err := f.loadGlyph(int(gid), coords, 0, st)
		if err != nil {
			return 0, false
		}
		return a + (g.Phantom[1].X - g.Phantom0[1].X) - (g.Phantom[0].X - g.Phantom0[0].X), true
	}
	return 0, false
}

// Glyph loads the outline of gid at the normalized coords (nil = default
// outline). Composite glyphs are flattened. On malformed gvar data the
// default outline is returned; an error means the glyph itself could not
// be loaded.
func (f *Font) Glyph(gid uint16, coords []float64) (g *Glyph, err error) {
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			g, err = nil, errBad
		}
	}()
	if f.loca == nil || f.hmtx == nil {
		return nil, errBad
	}
	if IsDefault(coords) {
		coords = nil
	}
	st := &loadState{budget: glyphWorkBudget}
	g, err = f.loadGlyph(int(gid), coords, 0, st)
	if err == errBudget && coords != nil {
		st = &loadState{budget: glyphWorkBudget}
		g, err = f.loadGlyph(int(gid), nil, 0, st)
	}
	return g, err
}

// MVAR value tags.
const (
	MetricHorizAscender    = "hasc" // OS/2 sTypoAscender
	MetricHorizDescender   = "hdsc" // OS/2 sTypoDescender
	MetricHorizLineGap     = "hlgp" // OS/2 sTypoLineGap
	MetricHorizClipAscent  = "hcla" // OS/2 usWinAscent
	MetricHorizClipDescent = "hcld" // OS/2 usWinDescent
	MetricXHeight          = "xhgt"
	MetricCapHeight        = "cpht"
	MetricUnderlineOffset  = "undo"
	MetricUnderlineSize    = "unds"
	MetricStrikeoutOffset  = "stro"
	MetricStrikeoutSize    = "strs"
)

// MetricDelta returns the MVAR delta (font units) for a value tag at the
// normalized coords (0 when absent).
func (f *Font) MetricDelta(tag string, coords []float64) float64 {
	if f.mvar == nil {
		return 0
	}
	r, ok := f.mvarRecs[tag]
	if !ok {
		return 0
	}
	return f.mvar.Delta(r[0], r[1], coords)
}
