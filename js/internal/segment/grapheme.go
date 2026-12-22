package segment

import "unicode/utf8"

// Grapheme_Cluster_Break property values (low 4 bits of gbTable values).
const (
	gbOther = iota
	gbCR
	gbLF
	gbControl
	gbExtend
	gbZWJ
	gbRI
	gbPrepend
	gbSpacingMark
	gbL
	gbV
	gbT
	gbLV
	gbLVT
)

const (
	gbfExtPict = 1 << 4
	incbShift  = 5
	incbLinker = 1
	incbCons   = 2
	incbExtend = 3
)

// graphemeState carries the context needed by GB9c, GB11 and GB12/13.
type graphemeState struct {
	prev   uint16 // full property of the previous rune
	ri     int    // consecutive RI count ending at the previous rune
	emoji  uint8  // 0: none, 1: ExtPict Extend*, 2: ExtPict Extend* ZWJ
	incb   uint8  // 0: none, 1: Consonant [Extend|Linker]* (no linker), 2: ... with a Linker
	primed bool
}

// step reports whether there is a boundary before a rune with property p,
// and advances the state.
func (st *graphemeState) step(p uint16) bool {
	brk := true
	if st.primed {
		brk = gbBoundary(st, p)
	}
	st.primed = true
	c := p & 0xF
	// update RI count
	if c == gbRI {
		st.ri++
	} else {
		st.ri = 0
	}
	// emoji state
	switch {
	case p&gbfExtPict != 0:
		st.emoji = 1
	case c == gbExtend && st.emoji == 1:
	case c == gbZWJ && st.emoji == 1:
		st.emoji = 2
	default:
		st.emoji = 0
	}
	// InCB state
	switch (p >> incbShift) & 3 {
	case incbCons:
		st.incb = 1
	case incbLinker:
		if st.incb > 0 {
			st.incb = 2
		}
	case incbExtend:
	default:
		st.incb = 0
	}
	st.prev = p
	return brk
}

func gbBoundary(st *graphemeState, p uint16) bool {
	a, b := st.prev&0xF, p&0xF
	switch {
	case a == gbCR && b == gbLF: // GB3
		return false
	case a == gbCR || a == gbLF || a == gbControl: // GB4
		return true
	case b == gbCR || b == gbLF || b == gbControl: // GB5
		return true
	case a == gbL && (b == gbL || b == gbV || b == gbLV || b == gbLVT): // GB6
		return false
	case (a == gbLV || a == gbV) && (b == gbV || b == gbT): // GB7
		return false
	case (a == gbLVT || a == gbT) && b == gbT: // GB8
		return false
	case b == gbExtend || b == gbZWJ || b == gbSpacingMark: // GB9, GB9a
		return false
	case a == gbPrepend: // GB9b
		return false
	case st.incb == 2 && (p>>incbShift)&3 == incbCons: // GB9c
		return false
	case st.emoji == 2 && a == gbZWJ && p&gbfExtPict != 0: // GB11
		return false
	case a == gbRI && b == gbRI: // GB12, GB13
		return st.ri%2 == 0
	}
	return true
}

// GraphemeBoundaries returns the extended grapheme cluster boundaries of s
// as ascending byte offsets, including 0 and len(s). For "" it returns [0].
func GraphemeBoundaries(s string) []int {
	out := make([]int, 0, len(s)/2+2)
	var st graphemeState
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if st.step(gbProp(r)) {
			out = append(out, i)
		}
		i += sz
	}
	return append(out, len(s))
}

// FirstGrapheme returns the byte length of the first grapheme cluster of s.
func FirstGrapheme(s string) int {
	var st graphemeState
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if st.step(gbProp(r)) && i > 0 {
			return i
		}
		i += sz
	}
	return len(s)
}

// GraphemeCount returns the number of extended grapheme clusters in s.
func GraphemeCount(s string) int {
	n := 0
	var st graphemeState
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if st.step(gbProp(r)) {
			n++
		}
		i += sz
	}
	return n
}
