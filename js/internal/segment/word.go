package segment

import "unicode"

// Word_Break property values (low 5 bits of wbTable values).
const (
	wbOther = iota
	wbCR
	wbLF
	wbNewline
	wbExtend
	wbZWJ
	wbRI
	wbFormat
	wbKatakana
	wbHL
	wbALetter
	wbSingleQuote
	wbDoubleQuote
	wbMidNumLet
	wbMidLetter
	wbMidNum
	wbNumeric
	wbExtendNumLet
	wbWSegSpace
)

const wbfExtPict = 1 << 5

// WordBoundaries returns the UAX #29 word boundaries of s as ascending byte
// offsets, including 0 and len(s). For "" it returns [0].
func WordBoundaries(s string) []int {
	if s == "" {
		return []int{0}
	}
	rs, offs := decode(s)
	n := len(rs)
	props := make([]uint16, n)
	for i, r := range rs {
		props[i] = wbProp(r)
	}
	cls := func(i int) uint16 { return props[i] & 0x1F }
	// WB4: Extend/Format/ZWJ attach to the preceding character, unless that
	// is a newline (or there is none).
	sig := make([]int32, 0, n)
	sigOf := make([]int32, n)
	absorbed := make([]bool, n)
	for i := 0; i < n; i++ {
		c := cls(i)
		if i > 0 && (c == wbExtend || c == wbFormat || c == wbZWJ) {
			pc := cls(i - 1)
			if pc != wbNewline && pc != wbCR && pc != wbLF {
				absorbed[i] = true
			}
		}
		if !absorbed[i] {
			sig = append(sig, int32(i))
		}
		sigOf[i] = int32(len(sig) - 1)
	}
	ns := len(sig)
	sc := func(k int) uint16 {
		if k < 0 || k >= ns {
			return 0xFF
		}
		return cls(int(sig[k]))
	}
	riRun := make([]int32, ns)
	for k := 0; k < ns; k++ {
		if sc(k) == wbRI {
			riRun[k] = 1
			if k > 0 {
				riRun[k] += riRun[k-1]
			}
		}
	}
	ahl := func(c uint16) bool { return c == wbALetter || c == wbHL }
	midLetQ := func(c uint16) bool { return c == wbMidLetter || c == wbMidNumLet || c == wbSingleQuote }
	midNumQ := func(c uint16) bool { return c == wbMidNum || c == wbMidNumLet || c == wbSingleQuote }

	out := make([]int, 0, n/3+2)
	out = append(out, 0)
	for i := 1; i < n; i++ {
		rp, rc := cls(i-1), cls(i)
		brk := true
		switch {
		case rp == wbCR && rc == wbLF: // WB3
			brk = false
		case rp == wbNewline || rp == wbCR || rp == wbLF: // WB3a
			brk = true
		case rc == wbNewline || rc == wbCR || rc == wbLF: // WB3b
			brk = true
		case rp == wbZWJ && props[i]&wbfExtPict != 0: // WB3c
			brk = false
		case rp == wbWSegSpace && rc == wbWSegSpace: // WB3d
			brk = false
		case absorbed[i]: // WB4
			brk = false
		default:
			k := int(sigOf[i])
			a, b := sc(k-1), sc(k)
			a2, b2 := sc(k-2), sc(k+1)
			switch {
			case ahl(a) && ahl(b): // WB5
				brk = false
			case ahl(a) && midLetQ(b) && ahl(b2): // WB6
				brk = false
			case ahl(a2) && midLetQ(a) && ahl(b): // WB7
				brk = false
			case a == wbHL && b == wbSingleQuote: // WB7a
				brk = false
			case a == wbHL && b == wbDoubleQuote && b2 == wbHL: // WB7b
				brk = false
			case a2 == wbHL && a == wbDoubleQuote && b == wbHL: // WB7c
				brk = false
			case a == wbNumeric && b == wbNumeric, ahl(a) && b == wbNumeric, a == wbNumeric && ahl(b): // WB8-10
				brk = false
			case a2 == wbNumeric && midNumQ(a) && b == wbNumeric: // WB11
				brk = false
			case a == wbNumeric && midNumQ(b) && b2 == wbNumeric: // WB12
				brk = false
			case a == wbKatakana && b == wbKatakana: // WB13
				brk = false
			case (ahl(a) || a == wbNumeric || a == wbKatakana || a == wbExtendNumLet) && b == wbExtendNumLet: // WB13a
				brk = false
			case a == wbExtendNumLet && (ahl(b) || b == wbNumeric || b == wbKatakana): // WB13b
				brk = false
			case a == wbRI && b == wbRI: // WB15, WB16
				brk = riRun[k-1]%2 == 0
			}
		}
		if brk {
			out = append(out, offs[i])
		}
	}
	return append(out, len(s))
}

// IsWordLike reports whether a segment produced by WordBoundaries is a
// "word" (contains a letter or digit) rather than spaces or punctuation.
func IsWordLike(seg string) bool {
	for _, r := range seg {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return true
		}
		switch wbProp(r) & 0x1F {
		case wbALetter, wbHL, wbNumeric, wbKatakana, wbExtendNumLet:
			return true
		}
	}
	return false
}
