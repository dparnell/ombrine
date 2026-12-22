package ot

// coverageIndex returns the coverage index of glyph g in coverage table c,
// or -1.
func coverageIndex(c data, g uint16) int {
	switch c.u16(0) {
	case 1:
		n := c.u16(2)
		if !c.has(4, 2*n) {
			n = (len(c) - 4) / 2
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			v := uint16(c.u16(4 + 2*m))
			switch {
			case v < g:
				lo = m + 1
			case v > g:
				hi = m
			default:
				return m
			}
		}
	case 2:
		n := c.u16(2)
		if !c.has(4, 6*n) {
			n = (len(c) - 4) / 6
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			r := 4 + 6*m
			s, e := uint16(c.u16(r)), uint16(c.u16(r+2))
			switch {
			case e < g:
				lo = m + 1
			case s > g:
				hi = m
			default:
				return c.u16(r+4) + int(g-s)
			}
		}
	}
	return -1
}

// coverageGlyphs calls fn for each glyph of coverage c with its index
// (bounded to 65536 glyphs).
func coverageGlyphs(c data, fn func(g uint16, idx int)) {
	switch c.u16(0) {
	case 1:
		n := c.u16(2)
		for i := 0; i < n && c.has(4+2*i, 2); i++ {
			fn(uint16(c.u16(4+2*i)), i)
		}
	case 2:
		n := c.u16(2)
		total := 0
		for i := 0; i < n && c.has(4+6*i, 6); i++ {
			r := 4 + 6*i
			s, e, si := c.u16(r), c.u16(r+2), c.u16(r+4)
			for g := s; g <= e && total < 65536; g++ {
				fn(uint16(g), si+g-s)
				total++
			}
		}
	}
}

// classOf returns the class of glyph g in ClassDef table c (0 when absent).
func classOf(c data, g uint16) int {
	switch c.u16(0) {
	case 1:
		start := c.u16(2)
		n := c.u16(4)
		i := int(g) - start
		if i >= 0 && i < n {
			return c.u16(6 + 2*i)
		}
	case 2:
		n := c.u16(2)
		if !c.has(4, 6*n) {
			n = (len(c) - 4) / 6
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			r := 4 + 6*m
			s, e := uint16(c.u16(r)), uint16(c.u16(r+2))
			switch {
			case e < g:
				lo = m + 1
			case s > g:
				hi = m
			default:
				return c.u16(r + 4)
			}
		}
	}
	return 0
}

// digest is a fast probabilistic glyph set (HarfBuzz's set digest): three
// 64-bit masks over different bit slices of the glyph ID. may(g) is false
// only if g is certainly not in the set.
type digest struct {
	a, b, c uint64
}

func (d *digest) add(g uint16) {
	d.a |= 1 << (g & 63)
	d.b |= 1 << ((g >> 4) & 63)
	d.c |= 1 << ((g >> 9) & 63)
}

func (d *digest) addRange(s, e uint16) {
	d.a |= bitsRange(uint(s), uint(e))
	d.b |= bitsRange(uint(s)>>4, uint(e)>>4)
	d.c |= bitsRange(uint(s)>>9, uint(e)>>9)
}

// bitsRange returns the mask of bits x&63 for x in [lo, hi].
func bitsRange(lo, hi uint) uint64 {
	if hi < lo {
		return 0
	}
	if hi-lo >= 63 {
		return ^uint64(0)
	}
	var m uint64
	for x := lo; x <= hi; x++ {
		m |= 1 << (x & 63)
	}
	return m
}

func (d *digest) union(o digest) { d.a |= o.a; d.b |= o.b; d.c |= o.c }

func (d digest) may(g uint16) bool {
	return d.a&(1<<(g&63)) != 0 && d.b&(1<<((g>>4)&63)) != 0 && d.c&(1<<((g>>9)&63)) != 0
}

func (d digest) intersects(o digest) bool {
	return d.a&o.a != 0 && d.b&o.b != 0 && d.c&o.c != 0
}

func fullDigest() digest { return digest{^uint64(0), ^uint64(0), ^uint64(0)} }

// digestBudget bounds the work of building lookup digests per table;
// once spent, digests become full (always "may match").
var digestBudget = 1 << 22

// addCoverage adds the glyphs of coverage c to d, charging budget.
func (d *digest) addCoverage(c data, budget *int) {
	n := c.u16(2)
	*budget -= n + 1
	if *budget < 0 {
		*d = fullDigest()
		return
	}
	switch c.u16(0) {
	case 1:
		for i := 0; i < n && c.has(4+2*i, 2); i++ {
			d.add(uint16(c.u16(4 + 2*i)))
		}
	case 2:
		for i := 0; i < n && c.has(4+6*i, 6); i++ {
			s, e := c.u16(4+6*i), c.u16(4+6*i+2)
			if e >= s {
				d.addRange(uint16(s), uint16(e))
			}
		}
	default:
		*d = fullDigest()
	}
}

// deviceDelta returns the adjustment of a Device or VariationIndex table
// in font units. Device (hinting) tables apply only at a given ppem, which
// unhinted rendering ignores; VariationIndex tables use the variation
// store and the font's normalized coordinates.
func (f *Font) deviceDelta(d data) float64 {
	if d == nil || f.varStore == nil || len(f.coords) == 0 {
		return 0
	}
	if d.u16(4) != 0x8000 {
		return 0
	}
	return f.varStore(uint16(d.u16(0)), uint16(d.u16(2)), f.coords)
}
