package otvar

// NoVariationIndex is the (outer<<16 | inner) value meaning "no deltas".
const NoVariationIndex = 0xFFFFFFFF

const (
	maxRegionAxes = 64
	maxIVSData    = 1 << 14
)

type regionAxis struct{ start, peak, end float64 }

type ivData struct {
	itemCount int
	wordCount int  // number of "word" (16- or 32-bit) delta columns
	long      bool // LONG_WORDS: words are 32-bit, the rest 16-bit
	regions   []uint16
	rows      []byte
	rowSize   int
}

// ItemVariationStore is a parsed OpenType ItemVariationStore (used by
// HVAR, MVAR, GDEF/GPOS device tables, avar v2, ...). It keeps references
// into the table bytes and is safe for concurrent use.
type ItemVariationStore struct {
	axisCount int
	regions   [][]regionAxis // [region][axis]
	data      []ivData
}

// ParseItemVariationStore parses an ItemVariationStore at the start of b.
// Malformed ItemVariationData subtables are dropped (their deltas read as
// zero); a malformed header or region list is an error.
func ParseItemVariationStore(b []byte) (s *ItemVariationStore, err error) {
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			s, err = nil, errBad
		}
	}()
	if len(b) < 8 || be16(b, 0) != 1 {
		return nil, errBad
	}
	regOff := int(be32(b, 2))
	n := int(be16(b, 6))
	if !has(b, 8, 4*n) {
		return nil, errBad
	}
	s = &ItemVariationStore{}
	if regOff != 0 {
		rl := sub(b, regOff)
		if len(rl) < 4 {
			return nil, errBad
		}
		ac := int(be16(rl, 0))
		rc := int(be16(rl, 2))
		if ac > maxRegionAxes || !has(rl, 4, rc*ac*6) {
			return nil, errBad
		}
		s.axisCount = ac
		s.regions = make([][]regionAxis, rc)
		flat := make([]regionAxis, rc*ac)
		for r := 0; r < rc; r++ {
			reg := flat[r*ac : (r+1)*ac : (r+1)*ac]
			for a := 0; a < ac; a++ {
				o := 4 + (r*ac+a)*6
				reg[a] = regionAxis{f2dot14(be16(rl, o)), f2dot14(be16(rl, o+2)), f2dot14(be16(rl, o+4))}
			}
			s.regions[r] = reg
		}
	}
	if n > maxIVSData {
		n = maxIVSData
	}
	s.data = make([]ivData, n)
	for i := 0; i < n; i++ {
		d := sub(b, int(be32(b, 8+4*i)))
		if be32(b, 8+4*i) == 0 || len(d) < 6 {
			continue
		}
		itemCount := int(be16(d, 0))
		wc := be16(d, 2)
		long := wc&0x8000 != 0
		wordCount := int(wc & 0x7FFF)
		rcount := int(be16(d, 4))
		if wordCount > rcount || !has(d, 6, 2*rcount) {
			continue
		}
		regs := make([]uint16, rcount)
		bad := false
		for j := range regs {
			regs[j] = be16(d, 6+2*j)
			if int(regs[j]) >= len(s.regions) {
				bad = true
			}
		}
		if bad {
			continue
		}
		rowSize := wordCount*2 + (rcount - wordCount)
		if long {
			rowSize *= 2
		}
		ro := 6 + 2*rcount
		if !has(d, ro, itemCount*rowSize) {
			continue
		}
		s.data[i] = ivData{itemCount: itemCount, wordCount: wordCount, long: long, regions: regs,
			rows: d[ro : ro+itemCount*rowSize], rowSize: rowSize}
	}
	return s, nil
}

// AxisCount returns the number of axes of the region list.
func (s *ItemVariationStore) AxisCount() int {
	if s == nil {
		return 0
	}
	return s.axisCount
}

func regionScalar(reg []regionAxis, coords []float64) float64 {
	sc := 1.0
	for i, ra := range reg {
		if ra.peak == 0 || ra.start > ra.peak || ra.peak > ra.end || (ra.start < 0 && ra.end > 0) {
			continue
		}
		v := 0.0
		if i < len(coords) {
			v = coords[i]
		}
		if v == ra.peak {
			continue
		}
		if v <= ra.start || v >= ra.end {
			return 0
		}
		if v < ra.peak {
			sc *= (v - ra.start) / (ra.peak - ra.start)
		} else {
			sc *= (ra.end - v) / (ra.end - ra.peak)
		}
	}
	return sc
}

// Scalars returns the scalar of every region at the normalized coords; pass
// it to DeltaScalars to avoid recomputing them for many lookups.
func (s *ItemVariationStore) Scalars(coords []float64) []float64 {
	if s == nil {
		return nil
	}
	out := make([]float64, len(s.regions))
	for i, r := range s.regions {
		out[i] = regionScalar(r, coords)
	}
	return out
}

// Delta returns the interpolated delta of item (outer, inner) at the
// normalized coords. Out-of-range indices and 0xFFFF/0xFFFF yield 0.
func (s *ItemVariationStore) Delta(outer, inner uint16, coords []float64) float64 {
	return s.delta(outer, inner, func(r int) float64 { return regionScalar(s.regions[r], coords) })
}

// DeltaScalars is Delta with precomputed region scalars (see Scalars).
func (s *ItemVariationStore) DeltaScalars(outer, inner uint16, scalars []float64) float64 {
	return s.delta(outer, inner, func(r int) float64 {
		if r < len(scalars) {
			return scalars[r]
		}
		return 0
	})
}

func (s *ItemVariationStore) delta(outer, inner uint16, scalar func(int) float64) (v float64) {
	if s == nil || (outer == 0xFFFF && inner == 0xFFFF) || int(outer) >= len(s.data) {
		return 0
	}
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			v = 0
		}
	}()
	d := &s.data[outer]
	if int(inner) >= d.itemCount || d.rowSize == 0 {
		return 0
	}
	row := d.rows[int(inner)*d.rowSize : (int(inner)+1)*d.rowSize]
	o := 0
	for j, r := range d.regions {
		var dv int32
		switch {
		case j < d.wordCount && d.long:
			dv = int32(be32(row, o))
			o += 4
		case j < d.wordCount || d.long:
			dv = int32(int16(be16(row, o)))
			o += 2
		default:
			dv = int32(int8(row[o]))
			o++
		}
		if dv == 0 {
			continue
		}
		if sc := scalar(int(r)); sc != 0 {
			v += sc * float64(dv)
		}
	}
	return v
}

// DeltaSetIndexMap maps glyph IDs (or other indices) to (outer, inner)
// ItemVariationStore indices.
type DeltaSetIndexMap struct {
	data      []byte
	count     int
	entrySize int
	innerBits uint
}

// ParseDeltaSetIndexMap parses a DeltaSetIndexMap (formats 0 and 1).
func ParseDeltaSetIndexMap(b []byte) (*DeltaSetIndexMap, error) {
	if len(b) < 4 {
		return nil, errBad
	}
	format := b[0]
	ef := b[1]
	var count, off int
	switch format {
	case 0:
		count, off = int(be16(b, 2)), 4
	case 1:
		if len(b) < 6 {
			return nil, errBad
		}
		count, off = int(be32(b, 2)), 6
	default:
		return nil, errBad
	}
	m := &DeltaSetIndexMap{entrySize: int(ef>>4&3) + 1, innerBits: uint(ef&0xF) + 1}
	if count < 0 || !has(b, off, count*m.entrySize) {
		return nil, errBad
	}
	m.count = count
	m.data = b[off : off+count*m.entrySize]
	return m, nil
}

// Map returns the (outer, inner) indices for index i; indices past the end
// use the last entry, as the spec requires. A nil map is the identity
// mapping (outer 0, inner i).
func (m *DeltaSetIndexMap) Map(i uint32) (outer, inner uint16) {
	if m == nil {
		if i > 0xFFFF {
			return 0xFFFF, 0xFFFF
		}
		return 0, uint16(i)
	}
	if m.count == 0 {
		return 0xFFFF, 0xFFFF
	}
	if int64(i) >= int64(m.count) {
		i = uint32(m.count - 1)
	}
	o := int(i) * m.entrySize
	var e uint32
	for k := 0; k < m.entrySize; k++ {
		e = e<<8 | uint32(m.data[o+k])
	}
	return uint16(e >> m.innerBits), uint16(e & (1<<m.innerBits - 1))
}
