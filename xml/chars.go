package xml

import "unicode/utf8"

var asciiNameStart, asciiName [128]bool

func init() {
	for c := 0; c < 128; c++ {
		b := byte(c)
		start := b == ':' || b == '_' || ('A' <= b && b <= 'Z') || ('a' <= b && b <= 'z')
		asciiNameStart[c] = start
		asciiName[c] = start || b == '-' || b == '.' || ('0' <= b && b <= '9')
	}
}

// isNameStartRune reports whether r matches NameStartChar (XML 1.0 5th ed.).
func isNameStartRune(r rune) bool {
	if r < 0x80 {
		return r >= 0 && asciiNameStart[r]
	}
	switch {
	case r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6, r >= 0xF8 && r <= 0x2FF,
		r >= 0x370 && r <= 0x37D, r >= 0x37F && r <= 0x1FFF, r >= 0x200C && r <= 0x200D,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF, r >= 0x3001 && r <= 0xD7FF,
		r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		return true
	}
	return false
}

// isNameRune reports whether r matches NameChar.
func isNameRune(r rune) bool {
	if r < 0x80 {
		return r >= 0 && asciiName[r]
	}
	return isNameStartRune(r) || r == 0xB7 || (r >= 0x300 && r <= 0x36F) || (r >= 0x203F && r <= 0x2040)
}

// isXMLChar reports whether r matches the Char production.
func isXMLChar(r rune) bool {
	switch {
	case r == 0x9 || r == 0xA || r == 0xD:
		return true
	case r >= 0x20 && r <= 0xD7FF, r >= 0xE000 && r <= 0xFFFD, r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isPubidChar(c byte) bool {
	if ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') {
		return true
	}
	switch c {
	case ' ', '\r', '\n', '-', '\'', '(', ')', '+', ',', '.', '/', ':', '=', '?', ';', '!', '*', '#', '@', '$', '_', '%':
		return true
	}
	return false
}

// scanNameAt returns the end of the Name starting at s[i], or ok=false if
// s[i] is not a NameStartChar (or i is at the end).
func scanNameAt(s string, i int) (end int, ok bool) {
	if i >= len(s) {
		return i, false
	}
	if c := s[i]; c < 0x80 {
		if !asciiNameStart[c] {
			return i, false
		}
		i++
	} else {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if !isNameStartRune(r) {
			return i, false
		}
		i += sz
	}
	for i < len(s) {
		c := s[i]
		if c < 0x80 {
			if !asciiName[c] {
				break
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if !isNameRune(r) {
			break
		}
		i += sz
	}
	return i, true
}

// isNCNameStart reports whether s begins with a NameStartChar other than ':'.
func isNCNameStart(s string) bool {
	if s == "" || s[0] == ':' {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return isNameStartRune(r)
}
