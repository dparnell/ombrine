// Package segment is a copy of browser/gfx/text/segment's grapheme cluster
// and word boundary code (UAX #29, Unicode 15.1) for Intl.Segmenter; js must
// not depend on gfx. Keep it in sync by copying, not importing.
package segment

import "unicode/utf8"

type rng16 struct {
	lo, hi rune
	v      uint16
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
	gbLatin [256]uint16
	wbLatin [256]uint16
)

func init() {
	for r := rune(0); r < 256; r++ {
		gbLatin[r] = lookup(gbTable[:], r, 0)
		wbLatin[r] = lookup(wbTable[:], r, 0)
	}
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
