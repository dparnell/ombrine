// Package wtf8 implements the canonical WTF-8 encoding used by the JS engine
// to store JavaScript (UTF-16) strings inside Go strings.
//
// WTF-8 is UTF-8 extended so that unpaired surrogate code units are encoded as
// ordinary 3-byte sequences (ED A0..BF 80..BF). In canonical form a surrogate
// pair is always encoded as the 4-byte UTF-8 sequence of the supplementary
// code point, so the mapping between UTF-16 code unit sequences and canonical
// WTF-8 strings is a bijection. Valid UTF-8 is valid canonical WTF-8.
package wtf8

import (
	"unicode/utf8"
)

// RuneError is returned for invalid encodings.
const RuneError = utf8.RuneError

// IsASCII reports whether s contains only ASCII bytes.
func IsASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// DecodeRune decodes the first WTF-8 sequence in s. Surrogate code points
// (U+D800..U+DFFF) are returned as-is. Invalid sequences yield (RuneError, 1).
func DecodeRune(s string) (rune, int) {
	n := len(s)
	if n == 0 {
		return RuneError, 0
	}
	c0 := s[0]
	if c0 < 0x80 {
		return rune(c0), 1
	}
	if c0 < 0xC2 {
		return RuneError, 1
	}
	if c0 < 0xE0 {
		if n < 2 || s[1]&0xC0 != 0x80 {
			return RuneError, 1
		}
		return rune(c0&0x1F)<<6 | rune(s[1]&0x3F), 2
	}
	if c0 < 0xF0 {
		if n < 3 || s[1]&0xC0 != 0x80 || s[2]&0xC0 != 0x80 {
			return RuneError, 1
		}
		r := rune(c0&0x0F)<<12 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F)
		if r < 0x800 {
			return RuneError, 1
		}
		return r, 3
	}
	if c0 < 0xF5 {
		if n < 4 || s[1]&0xC0 != 0x80 || s[2]&0xC0 != 0x80 || s[3]&0xC0 != 0x80 {
			return RuneError, 1
		}
		r := rune(c0&0x07)<<18 | rune(s[1]&0x3F)<<12 | rune(s[2]&0x3F)<<6 | rune(s[3]&0x3F)
		if r < 0x10000 || r > 0x10FFFF {
			return RuneError, 1
		}
		return r, 4
	}
	return RuneError, 1
}

// DecodeLastRune decodes the last WTF-8 sequence in s.
func DecodeLastRune(s string) (rune, int) {
	n := len(s)
	if n == 0 {
		return RuneError, 0
	}
	if s[n-1] < 0x80 {
		return rune(s[n-1]), 1
	}
	start := n - 1
	lim := n - 4
	if lim < 0 {
		lim = 0
	}
	for start > lim && s[start]&0xC0 == 0x80 {
		start--
	}
	r, size := DecodeRune(s[start:])
	if start+size != n {
		return RuneError, 1
	}
	return r, size
}

// AppendRune appends the WTF-8 encoding of r (which may be a surrogate).
// The caller is responsible for canonical form (not appending a low
// surrogate directly after a high surrogate).
func AppendRune(b []byte, r rune) []byte {
	switch {
	case r < 0:
		return append(b, 0xEF, 0xBF, 0xBD)
	case r < 0x80:
		return append(b, byte(r))
	case r < 0x800:
		return append(b, 0xC0|byte(r>>6), 0x80|byte(r)&0x3F)
	case r < 0x10000:
		return append(b, 0xE0|byte(r>>12), 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
	case r <= 0x10FFFF:
		return append(b, 0xF0|byte(r>>18), 0x80|byte(r>>12)&0x3F, 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
	}
	return append(b, 0xEF, 0xBF, 0xBD)
}

// RuneLen16 returns the number of UTF-16 code units needed for r.
func RuneLen16(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// FromUTF16 converts UTF-16 code units to canonical WTF-8.
func FromUTF16(u []uint16) string {
	ascii := true
	for _, c := range u {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		b := make([]byte, len(u))
		for i, c := range u {
			b[i] = byte(c)
		}
		return string(b)
	}
	b := make([]byte, 0, len(u)*2)
	return string(AppendUTF16(b, u))
}

// AppendUTF16 appends the canonical WTF-8 encoding of u to b.
func AppendUTF16(b []byte, u []uint16) []byte {
	for i := 0; i < len(u); i++ {
		c := u[i]
		if c < 0x80 {
			b = append(b, byte(c))
			continue
		}
		if c >= 0xD800 && c <= 0xDBFF && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			r := (rune(c)-0xD800)<<10 + (rune(u[i+1]) - 0xDC00) + 0x10000
			b = AppendRune(b, r)
			i++
			continue
		}
		b = AppendRune(b, rune(c))
	}
	return b
}

// ToUTF16 converts a WTF-8 string to UTF-16 code units.
func ToUTF16(s string) []uint16 {
	return AppendToUTF16(make([]uint16, 0, len(s)), s)
}

// AppendToUTF16 appends the UTF-16 code units of WTF-8 string s to dst.
func AppendToUTF16(dst []uint16, s string) []uint16 {
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			dst = append(dst, uint16(c))
			i++
			continue
		}
		r, size := DecodeRune(s[i:])
		i += size
		if r >= 0x10000 {
			r -= 0x10000
			dst = append(dst, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			dst = append(dst, uint16(r))
		}
	}
	return dst
}

// Len16 returns the UTF-16 length of WTF-8 string s.
func Len16(s string) int {
	n := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			n++
			i++
			continue
		}
		switch {
		case c >= 0xF0:
			n += 2
			i += 4
		case c >= 0xE0:
			n++
			i += 3
		case c >= 0xC0:
			n++
			i += 2
		default:
			n++
			i++
		}
	}
	return n
}

func isLoneHighTail(s string) bool {
	// last 3 bytes encode U+D800..U+DBFF: ED A0..AF xx
	n := len(s)
	return n >= 3 && s[n-3] == 0xED && s[n-2] >= 0xA0 && s[n-2] <= 0xAF
}

func isLoneLowHead(s string) bool {
	// first 3 bytes encode U+DC00..U+DFFF: ED B0..BF xx
	return len(s) >= 3 && s[0] == 0xED && s[1] >= 0xB0 && s[1] <= 0xBF
}

// NeedsJoin reports whether concatenating a and b requires surrogate joining.
func NeedsJoin(a, b string) bool {
	return isLoneHighTail(a) && isLoneLowHead(b)
}

// Concat concatenates two canonical WTF-8 strings, producing canonical WTF-8.
func Concat(a, b string) string {
	if NeedsJoin(a, b) {
		hi, _ := DecodeLastRune(a)
		lo, _ := DecodeRune(b)
		r := (hi-0xD800)<<10 + (lo - 0xDC00) + 0x10000
		buf := make([]byte, 0, len(a)+len(b))
		buf = append(buf, a[:len(a)-3]...)
		buf = AppendRune(buf, r)
		buf = append(buf, b[3:]...)
		return string(buf)
	}
	return a + b
}

// AppendString appends WTF-8 string s to buffer b keeping canonical form.
func AppendString(b []byte, s string) []byte {
	if len(b) >= 3 && isLoneHighTail(string(b[len(b)-3:])) && isLoneLowHead(s) {
		hi, _ := DecodeRune(string(b[len(b)-3:]))
		lo, _ := DecodeRune(s)
		r := (hi-0xD800)<<10 + (lo - 0xDC00) + 0x10000
		b = b[:len(b)-3]
		b = AppendRune(b, r)
		return append(b, s[3:]...)
	}
	return append(b, s...)
}

// AppendUnit appends a single UTF-16 code unit to a WTF-8 buffer keeping
// canonical form.
func AppendUnit(b []byte, c uint16) []byte {
	if c < 0x80 {
		return append(b, byte(c))
	}
	if c >= 0xDC00 && c <= 0xDFFF && len(b) >= 3 && isLoneHighTail(string(b[len(b)-3:])) {
		hi, _ := DecodeRune(string(b[len(b)-3:]))
		r := (hi-0xD800)<<10 + (rune(c) - 0xDC00) + 0x10000
		b = b[:len(b)-3]
		return AppendRune(b, r)
	}
	return AppendRune(b, rune(c))
}

// FromGo converts an arbitrary Go string to canonical WTF-8. Valid UTF-8 is
// returned unchanged; invalid bytes become U+FFFD; surrogate encodings in
// the input are kept (and pairs joined).
func FromGo(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	b := make([]byte, 0, len(s)+8)
	for i := 0; i < len(s); {
		r, size := DecodeRune(s[i:])
		if r == RuneError && size == 1 {
			b = append(b, 0xEF, 0xBF, 0xBD)
			i++
			continue
		}
		i += size
		if r >= 0xD800 && r <= 0xDFFF {
			var tmp [4]byte
			b = AppendString(b, string(AppendRune(tmp[:0], r)))
			continue
		}
		b = AppendRune(b, r)
	}
	return string(b)
}

// ToValidUTF8 converts WTF-8 to valid UTF-8 replacing lone surrogates with U+FFFD.
func ToValidUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, size := DecodeRune(s[i:])
		i += size
		if r >= 0xD800 && r <= 0xDFFF {
			r = RuneError
		}
		b = AppendRune(b, r)
	}
	return string(b)
}

// IsWellFormed reports whether s contains no lone surrogates.
func IsWellFormed(s string) bool {
	return utf8.ValidString(s)
}
