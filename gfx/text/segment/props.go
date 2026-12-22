// Package segment implements Unicode text segmentation for the browser's
// text stack: line-break opportunities (UAX #14), extended grapheme cluster
// and word boundaries (UAX #29) and the bidirectional algorithm (UAX #9).
//
// Character property tables are generated from the Unicode 15.1 UCD by
// gen_tables.go. All functions work on UTF-8 strings and report byte
// offsets; invalid UTF-8 bytes are treated as U+FFFD, one byte each.
// Every algorithm runs in linear time and never panics.
package segment

import "unicode/utf8"

//go:generate go run gen_tables.go -ucd /usr/share/unicode

type rng16 struct {
	lo, hi rune
	v      uint16
}

type bracket struct {
	r, pair rune
	open    bool
}

func lookup(t []rng16, r rune, def uint16) uint16 {
	lo, hi := 0, len(t)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if r < t[m].lo {
			hi = m
		} else if r > t[m].hi {
			lo = m + 1
		} else {
			return t[m].v
		}
	}
	return def
}

var (
	lbLatin   [256]uint16
	gbLatin   [256]uint16
	wbLatin   [256]uint16
	bidiLatin [256]uint16
)

func init() {
	for r := rune(0); r < 256; r++ {
		lbLatin[r] = lookup(lbTable[:], r, uint16(lbAL))
		gbLatin[r] = lookup(gbTable[:], r, 0)
		wbLatin[r] = lookup(wbTable[:], r, 0)
		bidiLatin[r] = lookup(bidiTable[:], r, 0)
	}
}

func lbProp(r rune) uint16 {
	if r >= 0 && r < 256 {
		return lbLatin[r]
	}
	return lookup(lbTable[:], r, uint16(lbAL))
}

func gbProp(r rune) uint16 {
	if r >= 0 && r < 256 {
		return gbLatin[r]
	}
	return lookup(gbTable[:], r, 0)
}

func wbProp(r rune) uint16 {
	if r >= 0 && r < 256 {
		return wbLatin[r]
	}
	return lookup(wbTable[:], r, 0)
}

func bidiProp(r rune) bidiClass {
	if r >= 0 && r < 256 {
		return bidiClass(bidiLatin[r])
	}
	return bidiClass(lookup(bidiTable[:], r, 0))
}

// decode returns the runes of s and their byte offsets (len(offs) == len(rs)+1).
func decode(s string) (rs []rune, offs []int) {
	n := utf8.RuneCountInString(s)
	rs = make([]rune, 0, n)
	offs = make([]int, 0, n+1)
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		rs = append(rs, r)
		offs = append(offs, i)
		i += sz
	}
	offs = append(offs, len(s))
	return
}

// MirrorRune returns the Bidi_Mirroring_Glyph of r, if any.
func MirrorRune(r rune) (rune, bool) {
	lo, hi := 0, len(mirrorTable)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		switch {
		case r < mirrorTable[m][0]:
			hi = m
		case r > mirrorTable[m][0]:
			lo = m + 1
		default:
			return mirrorTable[m][1], true
		}
	}
	return r, false
}

func bracketOf(r rune) (pair rune, open, ok bool) {
	lo, hi := 0, len(bracketTable)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		switch {
		case r < bracketTable[m].r:
			hi = m
		case r > bracketTable[m].r:
			lo = m + 1
		default:
			return bracketTable[m].pair, bracketTable[m].open, true
		}
	}
	return 0, false, false
}
