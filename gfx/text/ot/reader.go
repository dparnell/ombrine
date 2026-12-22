// Package ot is a pure-Go OpenType layout engine: GDEF, GSUB (lookup types
// 1–8) and GPOS (types 1–9) interpreted directly from the table bytes,
// script/language/feature selection, and script-specific shapers (Arabic
// joining, Indic/Khmer/Myanmar reordering, Thai/Lao, Hebrew, Hangul and a
// Universal Shaping Engine subset).
//
// Fonts are untrusted input: every read is bounds-checked, contextual
// recursion is depth-limited, every run has an operation budget, and the
// public entry points recover from panics (leaving the buffer in its
// pre-shaping state).
package ot

import "encoding/binary"

// data is a bounds-checked view of table bytes. Out-of-range reads return
// zero, so malformed offsets simply produce empty structures.
type data []byte

func (d data) u8(off int) int {
	if off < 0 || off >= len(d) {
		return 0
	}
	return int(d[off])
}

func (d data) u16(off int) int {
	if off < 0 || off+2 > len(d) {
		return 0
	}
	return int(binary.BigEndian.Uint16(d[off:]))
}

func (d data) i16(off int) int {
	return int(int16(d.u16(off)))
}

func (d data) u32(off int) uint32 {
	if off < 0 || off+4 > len(d) {
		return 0
	}
	return binary.BigEndian.Uint32(d[off:])
}

func (d data) tag(off int) Tag {
	return Tag(d.u32(off))
}

// sub returns the data starting at off (nil when off is out of range or
// zero-length is left).
func (d data) sub(off int) data {
	if off <= 0 || off >= len(d) {
		return nil
	}
	return d[off:]
}

// sub16 follows a 16-bit offset stored at field offset off (0 = null).
func (d data) sub16(off int) data {
	return d.sub(d.u16(off))
}

// sub32 follows a 32-bit offset stored at field offset off.
func (d data) sub32(off int) data {
	v := d.u32(off)
	if v == 0 || v >= uint32(len(d)) {
		return nil
	}
	return d[v:]
}

// has reports whether n bytes are readable at off.
func (d data) has(off, n int) bool {
	return off >= 0 && n >= 0 && off+n <= len(d)
}

// Tag is an OpenType 4-byte tag.
type Tag uint32

// MakeTag builds a tag from a string (padded with spaces).
func MakeTag(s string) Tag {
	var b [4]byte
	for i := range b {
		b[i] = ' '
		if i < len(s) {
			b[i] = s[i]
		}
	}
	return Tag(binary.BigEndian.Uint32(b[:]))
}

func (t Tag) String() string {
	b := []byte{byte(t >> 24), byte(t >> 16), byte(t >> 8), byte(t)}
	return string(b)
}
