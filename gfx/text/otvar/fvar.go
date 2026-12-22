package otvar

import "math"

// Limits on fvar/avar sizes (the spec has no hard limits; real fonts stay
// far below these).
const (
	maxAxes      = 64
	maxInstances = 1024
	maxAvarMaps  = 4096
)

// Axis is one fvar variation axis. Values are user-space coordinates.
type Axis struct {
	Tag               string
	Min, Default, Max float64
	Flags             uint16 // bit 0: HIDDEN_AXIS
	NameID            uint16 // name table ID of the axis name
}

// Hidden reports whether the axis should not be exposed in user interfaces.
func (a Axis) Hidden() bool { return a.Flags&1 != 0 }

// NamedInstance is one fvar named instance.
type NamedInstance struct {
	SubfamilyNameID  uint16
	PostScriptNameID uint16    // 0 or 0xFFFF when absent
	Coords           []float64 // user coordinates, one per axis
}

// ParseFvar parses an fvar table. Axes with min > default or max < default
// are repaired by collapsing the offending side onto the default.
func ParseFvar(b []byte) (axes []Axis, instances []NamedInstance, err error) {
	defer func() {
		if r := recover(); r != nil {
			caught(r)
			axes, instances, err = nil, nil, errBad
		}
	}()
	if len(b) < 16 || be16(b, 0) != 1 {
		return nil, nil, errBad
	}
	axesOff := int(be16(b, 4))
	axisCount := int(be16(b, 8))
	axisSize := int(be16(b, 10))
	instCount := int(be16(b, 12))
	instSize := int(be16(b, 14))
	if axisCount == 0 || axisCount > maxAxes || axisSize < 20 || !has(b, axesOff, axisCount*axisSize) {
		return nil, nil, errBad
	}
	axes = make([]Axis, 0, axisCount)
	for i := 0; i < axisCount; i++ {
		o := axesOff + i*axisSize
		a := Axis{
			Tag:     string(b[o : o+4]),
			Min:     fixed1616(be32(b, o+4)),
			Default: fixed1616(be32(b, o+8)),
			Max:     fixed1616(be32(b, o+12)),
			Flags:   be16(b, o+16),
			NameID:  be16(b, o+18),
		}
		if a.Min > a.Default {
			a.Min = a.Default
		}
		if a.Max < a.Default {
			a.Max = a.Default
		}
		axes = append(axes, a)
	}
	instOff := axesOff + axisCount*axisSize
	if instCount > maxInstances {
		instCount = maxInstances
	}
	if instSize >= 4+4*axisCount {
		for i := 0; i < instCount; i++ {
			o := instOff + i*instSize
			if !has(b, o, instSize) {
				break
			}
			ni := NamedInstance{SubfamilyNameID: be16(b, o), Coords: make([]float64, axisCount)}
			for j := range ni.Coords {
				ni.Coords[j] = fixed1616(be32(b, o+4+4*j))
			}
			if instSize >= 6+4*axisCount {
				ni.PostScriptNameID = be16(b, o+4+4*axisCount)
			}
			instances = append(instances, ni)
		}
	}
	return axes, instances, nil
}

// avarMap is one axis segment map (fromCoordinate → toCoordinate).
type avarMap [][2]float64

// avar is a parsed avar table.
type avar struct {
	maps []avarMap // per axis; nil entries = identity
	// avar v2
	idxMap *DeltaSetIndexMap
	store  *ItemVariationStore
}

// parseAvar parses avar v1 (and v2 when present) for axisCount axes.
// Segment maps that are not sorted are ignored (identity).
func parseAvar(b []byte, axisCount int) (*avar, error) {
	if len(b) < 8 {
		return nil, errBad
	}
	major := be16(b, 0)
	if major != 1 && major != 2 {
		return nil, errBad
	}
	if int(be16(b, 6)) != axisCount {
		return nil, errBad // spec: avar must be ignored if axis counts differ
	}
	av := &avar{maps: make([]avarMap, axisCount)}
	o := 8
	total := 0
	for i := 0; i < axisCount; i++ {
		n := int(be16(b, o))
		o += 2
		if !has(b, o, 4*n) {
			return nil, errBad
		}
		total += n
		if total > maxAvarMaps {
			return nil, errBad
		}
		m := make(avarMap, n)
		ok := true
		for j := 0; j < n; j++ {
			m[j] = [2]float64{f2dot14(be16(b, o+4*j)), f2dot14(be16(b, o+4*j+2))}
			if j > 0 && m[j][0] < m[j-1][0] {
				ok = false
			}
		}
		o += 4 * n
		if ok && n > 0 {
			av.maps[i] = m
		}
	}
	if major == 2 && has(b, o, 8) {
		if mo := int(be32(b, o)); mo != 0 {
			av.idxMap, _ = ParseDeltaSetIndexMap(sub(b, mo))
		}
		if so := int(be32(b, o+4)); so != 0 {
			av.store, _ = ParseItemVariationStore(sub(b, so))
		}
	}
	return av, nil
}

// apply maps a normalized coordinate through the segment map (piecewise
// linear, extrapolating with slope 1 outside the mapped range).
func (m avarMap) apply(v float64) float64 {
	n := len(m)
	if n == 0 {
		return v
	}
	if n == 1 || v <= m[0][0] {
		return v - m[0][0] + m[0][1]
	}
	i := 0
	for i < n && v > m[i][0] {
		i++
	}
	if i == n {
		return v - m[n-1][0] + m[n-1][1]
	}
	if v == m[i][0] {
		return m[i][1]
	}
	lo, hi := m[i-1], m[i]
	if hi[0] == lo[0] {
		return hi[1]
	}
	return lo[1] + (hi[1]-lo[1])*(v-lo[0])/(hi[0]-lo[0])
}

// normalizeDefault performs the default (pre-avar) normalization of a user
// coordinate on axis a.
func normalizeDefault(a Axis, v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	v = clamp(v, a.Min, a.Max)
	switch {
	case v < a.Default && a.Default > a.Min:
		return (v - a.Default) / (a.Default - a.Min)
	case v > a.Default && a.Max > a.Default:
		return (v - a.Default) / (a.Max - a.Default)
	}
	return 0
}
