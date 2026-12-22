package js

import (
	"strings"

	"browser/js/internal/wtf8"
)

// MaxStringLength is the maximum length of a JS string in UTF-16 code units.
const MaxStringLength = 1 << 28

// String is an immutable JavaScript string with UTF-16 semantics. It is
// stored as canonical WTF-8 (ASCII fast path) with a lazily computed UTF-16
// view for non-ASCII strings, or as a rope (concatenation tree) that is
// flattened on demand.
type jsString struct {
	s           string
	u           []uint16
	left, right *jsString
	n           int // length in UTF-16 code units
	nb          int // length in bytes (WTF-8)
	ascii       bool
}

var (
	emptyString = &jsString{ascii: true}
	strCache    = func() (c [128]*jsString) {
		for i := range c {
			c[i] = &jsString{s: string(rune(i)), n: 1, nb: 1, ascii: true}
		}
		return
	}()
)

func newFlatString(s string) *jsString {
	if len(s) == 0 {
		return emptyString
	}
	if len(s) == 1 && s[0] < 0x80 {
		return strCache[s[0]]
	}
	if wtf8.IsASCII(s) {
		return &jsString{s: s, n: len(s), nb: len(s), ascii: true}
	}
	return &jsString{s: s, n: wtf8.Len16(s), nb: len(s)}
}

func newStringFromGo(s string) *jsString { return newFlatString(wtf8.FromGo(s)) }

func newStringFromUnits(u []uint16) *jsString {
	if len(u) == 1 && u[0] < 0x80 {
		return strCache[u[0]]
	}
	s := wtf8.FromUTF16(u)
	st := newFlatString(s)
	if !st.ascii {
		st.u = u
	}
	return st
}

func unitString(c uint16) *jsString {
	if c < 0x80 {
		return strCache[c]
	}
	return newStringFromUnits([]uint16{c})
}

// Len returns the length in UTF-16 code units.
func (s *jsString) Len() int { return s.n }

func (s *jsString) isRope() bool { return s.left != nil }

// flat returns the canonical WTF-8 representation, flattening ropes.
func (s *jsString) flat() string {
	if s.left == nil {
		return s.s
	}
	buf := make([]byte, 0, s.nb)
	stack := make([]*jsString, 0, 16)
	stack = append(stack, s)
	ascii := s.ascii
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x.left != nil {
			stack = append(stack, x.right, x.left)
			continue
		}
		if ascii {
			buf = append(buf, x.s...)
		} else {
			buf = wtf8.AppendString(buf, x.s)
		}
	}
	s.s = string(buf)
	s.nb = len(s.s)
	s.left, s.right = nil, nil
	return s.s
}

// units returns the UTF-16 code units (cached for non-ASCII strings).
func (s *jsString) units() []uint16 {
	if s.u != nil {
		return s.u
	}
	f := s.flat()
	if s.ascii {
		u := make([]uint16, len(f))
		for i := 0; i < len(f); i++ {
			u[i] = uint16(f[i])
		}
		s.u = u
		return u
	}
	if s.u == nil {
		s.u = wtf8.ToUTF16(f)
	}
	return s.u
}

// At returns the UTF-16 code unit at index i (0 <= i < Len()).
func (s *jsString) At(i int) uint16 {
	if s.ascii {
		return uint16(s.flat()[i])
	}
	return s.units()[i]
}

// CodePointAt returns the code point at i and the number of units it spans.
func (s *jsString) CodePointAt(i int) (rune, int) {
	c := s.At(i)
	if c >= 0xD800 && c <= 0xDBFF && i+1 < s.n {
		d := s.At(i + 1)
		if d >= 0xDC00 && d <= 0xDFFF {
			return (rune(c)-0xD800)<<10 + (rune(d) - 0xDC00) + 0x10000, 2
		}
	}
	return rune(c), 1
}

// GoString returns a valid UTF-8 Go string (lone surrogates become U+FFFD).
func (s *jsString) GoString() string { return wtf8.ToValidUTF8(s.flat()) }

func (s *jsString) String() string { return s.GoString() }

// Equals compares two strings.
func (s *jsString) Equals(o *jsString) bool {
	if s == o {
		return true
	}
	if s.n != o.n || s.nb != o.nb && s.left == nil && o.left == nil {
		return false
	}
	return s.flat() == o.flat()
}

// Compare compares strings by UTF-16 code units: -1, 0, 1.
func (s *jsString) Compare(o *jsString) int {
	if s.ascii && o.ascii {
		return strings.Compare(s.flat(), o.flat())
	}
	a, b := s.flat(), o.flat()
	// Byte order of WTF-8 equals code point order; UTF-16 order differs only
	// for supplementary characters vs U+E000..U+FFFF. Fall back to units
	// when both contain non-BMP.
	if !hasSupplementary(a) && !hasSupplementary(b) {
		return strings.Compare(a, b)
	}
	ua, ub := s.units(), o.units()
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] != ub[i] {
			if ua[i] < ub[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ua) < len(ub):
		return -1
	case len(ua) > len(ub):
		return 1
	}
	return 0
}

func hasSupplementary(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xF0 {
			return true
		}
	}
	return false
}

// Substring returns units [from, to).
func (s *jsString) Substring(from, to int) *jsString {
	if from <= 0 && to >= s.n {
		return s
	}
	if from >= to {
		return emptyString
	}
	if s.ascii {
		return newFlatString(s.flat()[from:to])
	}
	u := s.units()
	return newStringFromUnits(append([]uint16(nil), u[from:to]...))
}

// IndexOf finds sub in s starting at from; -1 if absent.
func (s *jsString) IndexOf(sub *jsString, from int) int {
	if from < 0 {
		from = 0
	}
	if sub.n == 0 {
		if from > s.n {
			return -1
		}
		return from
	}
	if from+sub.n > s.n {
		return -1
	}
	if s.ascii && sub.ascii {
		i := strings.Index(s.flat()[from:], sub.flat())
		if i < 0 {
			return -1
		}
		return i + from
	}
	if sub.ascii || !s.ascii {
		a, b := s.units(), sub.units()
		return indexUnits(a, b, from)
	}
	return -1
}

func indexUnits(a, b []uint16, from int) int {
	n := len(b)
	first := b[0]
outer:
	for i := from; i+n <= len(a); i++ {
		if a[i] != first {
			continue
		}
		for j := 1; j < n; j++ {
			if a[i+j] != b[j] {
				continue outer
			}
		}
		return i
	}
	return -1
}

// LastIndexOf finds the last occurrence of sub at or before from.
func (s *jsString) LastIndexOf(sub *jsString, from int) int {
	if from > s.n-sub.n {
		from = s.n - sub.n
	}
	if from < 0 {
		return -1
	}
	if sub.n == 0 {
		return from
	}
	a, b := s.units(), sub.units()
	for i := from; i >= 0; i-- {
		match := true
		for j := 0; j < len(b); j++ {
			if a[i+j] != b[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// concatStrings concatenates with rope support.
func concatStrings(a, b *jsString) *jsString {
	if a.n == 0 {
		return b
	}
	if b.n == 0 {
		return a
	}
	nb := a.nb + b.nb
	if nb <= 48 {
		return newFlatStringKnown(wtf8.Concat(a.flat(), b.flat()), a.n+b.n, a.ascii && b.ascii)
	}
	// keep left-deep ropes from s += "x" loops compact by merging short tails
	if a.left != nil && a.right.left == nil && b.left == nil && a.right.nb+b.nb <= 64 {
		r := a.right
		merged := newFlatStringKnown(wtf8.Concat(r.s, b.flat()), r.n+b.n, r.ascii && b.ascii)
		return &jsString{left: a.left, right: merged, n: a.n + b.n, nb: nb, ascii: a.ascii && b.ascii}
	}
	// and right-deep ropes from s = "x" + s loops likewise
	if b.left != nil && b.left.left == nil && a.left == nil && a.nb+b.left.nb <= 64 {
		l := b.left
		merged := newFlatStringKnown(wtf8.Concat(a.s, l.s), a.n+l.n, a.ascii && l.ascii)
		return &jsString{left: merged, right: b.right, n: a.n + b.n, nb: nb, ascii: a.ascii && b.ascii}
	}
	return &jsString{left: a, right: b, n: a.n + b.n, nb: nb, ascii: a.ascii && b.ascii}
}

func newFlatStringKnown(s string, n int, ascii bool) *jsString {
	if ascii && len(s) == 1 {
		return strCache[s[0]]
	}
	return &jsString{s: s, n: n, nb: len(s), ascii: ascii}
}

// stringBuilder accumulates a JS string.
type stringBuilder struct {
	buf     []byte
	n       int
	ascii   bool
	charged int // bytes of buf already charged to a Runtime
}

func newStringBuilder() *stringBuilder { return &stringBuilder{ascii: true} }

func (b *stringBuilder) appendStr(s *jsString) {
	f := s.flat()
	if s.ascii {
		b.buf = append(b.buf, f...)
	} else {
		b.ascii = false
		b.buf = wtf8.AppendString(b.buf, f)
	}
	b.n += s.n
}

func (b *stringBuilder) appendASCII(s string) {
	b.buf = append(b.buf, s...)
	b.n += len(s)
}

// appendWTF8 appends canonical WTF-8.
func (b *stringBuilder) appendWTF8(s string) {
	if wtf8.IsASCII(s) {
		b.appendASCII(s)
		return
	}
	b.ascii = false
	b.buf = wtf8.AppendString(b.buf, s)
	b.n += wtf8.Len16(s)
}

func (b *stringBuilder) appendUnit(c uint16) {
	if c >= 0x80 {
		b.ascii = false
	}
	b.buf = wtf8.AppendUnit(b.buf, c)
	b.n++
}

func (b *stringBuilder) appendRune(r rune) {
	if r >= 0x10000 {
		b.ascii = false
		b.buf = wtf8.AppendRune(b.buf, r)
		b.n += 2
		return
	}
	b.appendUnit(uint16(r))
}

func (b *stringBuilder) appendUnits(u []uint16) {
	for _, c := range u {
		b.appendUnit(c)
	}
}

func (b *stringBuilder) len() int { return b.n }

func (b *stringBuilder) String() *jsString {
	return newFlatStringKnown(string(b.buf), b.n, b.ascii)
}

type sbMark struct {
	nb, n int
	ascii bool
}

func (b *stringBuilder) mark() sbMark { return sbMark{len(b.buf), b.n, b.ascii} }

func (b *stringBuilder) reset(m sbMark) {
	b.buf = b.buf[:m.nb]
	b.n = m.n
	b.ascii = m.ascii
}
