package segment

import "unicode"

// Sentence segmentation: a simplified UAX #29 sentence breaker covering
// rules SB3-SB11 with approximate character classes.

const (
	sbOther = iota
	sbSep
	sbSp
	sbATerm
	sbSTerm
	sbClose
	sbUpper
	sbLower
	sbNumeric
	sbOLetter
	sbSContinue
	sbCR
	sbLF
)

func sbClass(r rune) int {
	switch r {
	case '\r':
		return sbCR
	case '\n':
		return sbLF
	case 0x85, 0x2028, 0x2029:
		return sbSep
	case '.', 0x2024, 0xfe52, 0xff0e:
		return sbATerm
	case '!', '?', 0x589, 0x61f, 0x6d4, 0x700, 0x701, 0x702, 0x964, 0x965, 0x203c, 0x203d, 0x2047, 0x2048, 0x2049,
		0x3002, 0xfe56, 0xfe57, 0xff01, 0xff1f, 0xff61:
		return sbSTerm
	case ',', '-', ':', ';', 0x55d, 0x60c, 0x60d, 0x7f8, 0x1802, 0x1808, 0x2013, 0x2014, 0x3001, 0xfe10, 0xfe11, 0xfe13,
		0xfe31, 0xfe32, 0xfe50, 0xfe51, 0xfe55, 0xfe58, 0xfe63, 0xff0c, 0xff0d, 0xff1a, 0xff1b, 0xff64:
		return sbSContinue
	case '"', '\'', '(', ')', '[', ']', '{', '}', 0xab, 0xbb:
		return sbClose
	}
	switch {
	case unicode.IsSpace(r):
		return sbSp
	case unicode.Is(unicode.Pe, r), unicode.Is(unicode.Ps, r), unicode.Is(unicode.Pi, r), unicode.Is(unicode.Pf, r):
		return sbClose
	case unicode.IsUpper(r) || unicode.IsTitle(r):
		return sbUpper
	case unicode.IsLower(r):
		return sbLower
	case unicode.IsDigit(r):
		return sbNumeric
	case unicode.IsLetter(r):
		return sbOLetter
	}
	return sbOther
}

// SentenceBoundaries returns sentence boundaries of s as ascending byte
// offsets, including 0 and len(s). For "" it returns [0].
func SentenceBoundaries(s string) []int {
	if s == "" {
		return []int{0}
	}
	rs, offs := decode(s)
	n := len(rs)
	cls := make([]int, n)
	for i, r := range rs {
		cls[i] = sbClass(r)
	}
	out := []int{0}
	brk := func(i int) {
		if i < n && offs[i] > out[len(out)-1] {
			out = append(out, offs[i])
		}
	}
	isSep := func(c int) bool { return c == sbSep || c == sbCR || c == sbLF }
	for i := 0; i < n; i++ {
		c := cls[i]
		switch {
		case c == sbCR:
			if i+1 < n && cls[i+1] == sbLF {
				i++
			}
			brk(i + 1)
		case isSep(c):
			brk(i + 1)
		case c == sbATerm || c == sbSTerm:
			j := i + 1
			for j < n && cls[j] == sbClose {
				j++
			}
			for j < n && cls[j] == sbSp {
				j++
			}
			if j < n && isSep(cls[j]) {
				if cls[j] == sbCR && j+1 < n && cls[j+1] == sbLF {
					j++
				}
				brk(j + 1)
				i = j
				continue
			}
			if j >= n {
				i = n
				continue
			}
			if c == sbATerm {
				if i+1 < n && cls[i+1] == sbNumeric { // SB6
					continue
				}
				if i > 0 && (cls[i-1] == sbUpper || cls[i-1] == sbLower) && i+1 < n && cls[i+1] == sbUpper { // SB7
					continue
				}
				k := j // SB8
				for k < n {
					ck := cls[k]
					if ck == sbOLetter || ck == sbUpper || ck == sbLower || isSep(ck) || ck == sbSTerm || ck == sbATerm {
						break
					}
					k++
				}
				if k < n && cls[k] == sbLower {
					continue
				}
			}
			if nc := cls[j]; nc == sbSContinue || nc == sbATerm || nc == sbSTerm { // SB8a
				continue
			}
			brk(j)
			i = j - 1
		}
	}
	return append(out, len(s))
}
