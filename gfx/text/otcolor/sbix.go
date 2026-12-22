package otcolor

import "fmt"

// Sbix holds a parsed sbix table.
type Sbix struct {
	data      []byte
	numGlyphs int
	strikes   []sbixStrike
}

type sbixStrike struct {
	off  int64 // strike offset within the table
	ppem int
}

// maxDupe bounds 'dupe' indirections.
const maxDupe = 4

// ParseSbix parses an sbix table; numGlyphs comes from maxp.
func ParseSbix(b []byte, numGlyphs int) (t *Sbix, err error) {
	defer func() {
		if r := recover(); r != nil {
			t, err = nil, fmt.Errorf("otcolor: sbix panic: %v", r)
		}
	}()
	if numGlyphs <= 0 || numGlyphs > 65536 {
		return nil, ErrMalformed
	}
	c := &cursor{b: b}
	version := c.u16()
	c.u16() // flags
	n := int(c.u32())
	if c.bad || version != 1 {
		return nil, ErrMalformed
	}
	if n > maxStrikes {
		n = maxStrikes
	}
	t = &Sbix{data: b, numGlyphs: numGlyphs}
	for i := 0; i < n; i++ {
		o := int64(c.u32())
		if c.bad {
			break
		}
		ppem, ok := u16(b, int(o))
		if !ok || o <= 0 || ppem == 0 || subLen(b, o, 4+4*int64(numGlyphs+1)) == nil {
			continue
		}
		t.strikes = append(t.strikes, sbixStrike{off: o, ppem: int(ppem)})
	}
	if len(t.strikes) == 0 {
		return nil, ErrMalformed
	}
	return t, nil
}

// Strikes returns the available strike sizes (ppem).
func (t *Sbix) Strikes() []int {
	if t == nil {
		return nil
	}
	out := make([]int, len(t.strikes))
	for i, s := range t.strikes {
		out[i] = s.ppem
	}
	return out
}

// Has reports whether gid has a PNG graphic in any strike.
func (t *Sbix) Has(gid uint16) bool {
	if t == nil {
		return false
	}
	for i := range t.strikes {
		if _, ok := t.glyphInStrike(i, gid); ok {
			return true
		}
	}
	return false
}

// Glyph returns the PNG bitmap of gid from the best strike for ppem.
// Metrics: BearingX = originOffsetX, BearingY = originOffsetY + height;
// Advance is 0 (use hmtx).
func (t *Sbix) Glyph(gid uint16, ppem float64) (bm Bitmap, ok bool) {
	if t == nil {
		return Bitmap{}, false
	}
	defer func() {
		if recover() != nil {
			bm, ok = Bitmap{}, false
		}
	}()
	for _, si := range pickOrder(t.Strikes(), ppem) {
		if bm, ok := t.glyphInStrike(si, gid); ok {
			return bm, true
		}
	}
	return Bitmap{}, false
}

func (t *Sbix) glyphInStrike(si int, gid uint16) (Bitmap, bool) {
	s := t.strikes[si]
	for hop := 0; hop <= maxDupe; hop++ {
		if int(gid) >= t.numGlyphs {
			return Bitmap{}, false
		}
		a, ok1 := u32(t.data, int(s.off)+4+4*int(gid))
		b, ok2 := u32(t.data, int(s.off)+4+4*(int(gid)+1))
		if !ok1 || !ok2 || b <= a || b-a < 8 {
			return Bitmap{}, false
		}
		g := subLen(t.data, s.off+int64(a), int64(b-a))
		if g == nil {
			return Bitmap{}, false
		}
		ox, _ := i16(g, 0)
		oy, _ := i16(g, 2)
		switch string(g[4:8]) {
		case "png ":
			png := g[8:]
			w, h, ok := PNGSize(png)
			if !ok {
				return Bitmap{}, false
			}
			return Bitmap{PNG: png, Width: w, Height: h, BearingX: int(ox), BearingY: int(oy) + h, PPEM: s.ppem}, true
		case "dupe":
			ng, ok := u16(g, 8)
			if !ok {
				return Bitmap{}, false
			}
			gid = ng
		default:
			return Bitmap{}, false // jpg, tiff, pdf, mask: unsupported
		}
	}
	return Bitmap{}, false
}
