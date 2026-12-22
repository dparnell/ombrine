package otcolor

import (
	"fmt"
	"image/color"
)

// CPAL is a parsed color palette table.
type CPAL struct {
	// Palettes holds the palettes; each has NumEntries colors (straight
	// alpha). Index 0 is the default palette.
	Palettes   [][]color.NRGBA
	NumEntries int
	// Types holds the CPAL v1 palette type flags (bit 0 usable with light
	// background, bit 1 with dark background); nil for v0 or when absent.
	Types []uint32
}

// Caps on CPAL sizes (the format allows 65535 × 65535 references).
const (
	maxPalettes     = 256
	maxColorRecords = 1 << 16
)

// ParseCPAL parses a CPAL table (version 0 or 1).
func ParseCPAL(b []byte) (p *CPAL, err error) {
	defer func() {
		if r := recover(); r != nil {
			p, err = nil, fmt.Errorf("otcolor: CPAL panic: %v", r)
		}
	}()
	c := &cursor{b: b}
	version := c.u16()
	numEntries := int(c.u16())
	numPalettes := int(c.u16())
	numRecords := int(c.u16())
	recOff := int64(c.u32())
	if c.bad || version > 1 {
		return nil, ErrMalformed
	}
	if numPalettes > maxPalettes {
		numPalettes = maxPalettes
	}
	if numRecords > maxColorRecords {
		return nil, ErrMalformed
	}
	recs := subLen(b, recOff, int64(numRecords)*4)
	if recs == nil {
		return nil, ErrMalformed
	}
	p = &CPAL{NumEntries: numEntries}
	if numEntries == 0 {
		return p, nil
	}
	for i := 0; i < numPalettes; i++ {
		first := int(c.u16())
		if c.bad {
			return nil, ErrMalformed
		}
		pal := make([]color.NRGBA, numEntries)
		for j := 0; j < numEntries; j++ {
			k := first + j
			if k >= numRecords {
				// Out-of-range records: leave transparent black.
				break
			}
			r := recs[4*k : 4*k+4]
			pal[j] = color.NRGBA{R: r[2], G: r[1], B: r[0], A: r[3]}
		}
		p.Palettes = append(p.Palettes, pal)
	}
	if version == 1 {
		// v1 header continues after the index array.
		c2 := &cursor{b: b, off: 12 + 2*int(u16or0(b, 4))}
		typesOff := int64(c2.u32())
		if !c2.bad && typesOff != 0 {
			if t := subLen(b, typesOff, int64(len(p.Palettes))*4); t != nil {
				p.Types = make([]uint32, len(p.Palettes))
				for i := range p.Types {
					v, _ := u32(t, 4*i)
					p.Types[i] = v
				}
			}
		}
	}
	return p, nil
}

func u16or0(b []byte, off int) uint16 {
	v, _ := u16(b, off)
	return v
}

// Color returns entry idx of palette pal; ok=false if out of range.
func (p *CPAL) Color(pal, idx int) (color.NRGBA, bool) {
	if p == nil || pal < 0 || pal >= len(p.Palettes) || idx < 0 || idx >= len(p.Palettes[pal]) {
		return color.NRGBA{}, false
	}
	return p.Palettes[pal][idx], true
}
