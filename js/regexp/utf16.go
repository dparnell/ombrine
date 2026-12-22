package regexp

import "unicode/utf16"

// FromString converts a Go (UTF-8) string to UTF-16 code units.
func FromString(s string) []uint16 { return utf16.Encode([]rune(s)) }

// ToString converts UTF-16 code units to a Go string. Lone surrogates
// become U+FFFD.
func ToString(u []uint16) string { return string(utf16.Decode(u)) }

func isHigh(c rune) bool { return c >= 0xD800 && c <= 0xDBFF }
func isLow(c rune) bool  { return c >= 0xDC00 && c <= 0xDFFF }

func combine(hi, lo rune) rune { return (hi-0xD800)<<10 + (lo - 0xDC00) + 0x10000 }

// appendUTF16 appends code point c as UTF-16.
func appendUTF16(dst []uint16, c rune) []uint16 {
	if c >= 0x10000 {
		c -= 0x10000
		return append(dst, uint16(0xD800+(c>>10)), uint16(0xDC00+(c&0x3FF)))
	}
	return append(dst, uint16(c))
}
