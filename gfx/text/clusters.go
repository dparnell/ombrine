package text

import "unicode/utf8"

// Glyph.Cluster is a UTF-8 byte offset into the shaped string, the start
// of the grapheme-like cluster the glyph belongs to. Clusters are
// monotonic in logical order (non-decreasing for LTR runs; the Glyphs of
// an RTL run are in visual order, so clusters are non-increasing). DOM
// offsets (Selection, Range, caret APIs) count UTF-16 code units; these
// helpers convert between the two.

// UTF16Offset returns the number of UTF-16 code units in s[:byteOff].
// byteOff is clamped to [0, len(s)]; an offset inside a UTF-8 sequence
// counts that sequence as not yet reached.
func UTF16Offset(s string, byteOff int) int {
	byteOff = max(0, min(byteOff, len(s)))
	n := 0
	for i := 0; i < byteOff; {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if i+sz > byteOff {
			break
		}
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += sz
	}
	return n
}

// ByteOffset returns the UTF-8 byte offset in s of UTF-16 offset u16,
// clamped to [0, len(s)]. An offset between the two halves of a surrogate
// pair maps to the start of that character.
func ByteOffset(s string, u16 int) int {
	if u16 <= 0 {
		return 0
	}
	n := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if n+w > u16 {
			return i
		}
		n += w
	}
	return len(s)
}

// UTF16Clusters returns, for each glyph of gs shaped from s, its cluster
// as a UTF-16 offset. It is linear in len(s) + len(gs).
func (gs Glyphs) UTF16Clusters(s string) []int {
	out := make([]int, len(gs))
	if len(gs) == 0 {
		return out
	}
	// prefix table of UTF-16 offsets at each rune start
	idx := make([]int32, len(s)+1)
	n := int32(0)
	for i := 0; i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		for k := 0; k < sz; k++ {
			idx[i+k] = n
		}
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += sz
	}
	idx[len(s)] = n
	for i, g := range gs {
		out[i] = int(idx[max(0, min(g.Cluster, len(s)))])
	}
	return out
}
