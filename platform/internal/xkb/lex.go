package xkb

import "strconv"

type tokKind uint8

const (
	tEOF tokKind = iota
	tIdent
	tString
	tNum
	tKeyname
	tPunct
)

// token is one lexical token. s aliases the source (no allocation): the
// identifier, the string contents (escapes left as written), the number
// text or the key name without angle brackets. c is the punctuation byte.
type token struct {
	kind tokKind
	s    string
	c    byte
}

func (t token) is(c byte) bool { return t.kind == tPunct && t.c == c }

// maxKeynameLen bounds <key names>; xkbcommon uses at most 4 characters
// in practice but accepts longer ones.
const maxKeynameLen = 64

// lexer is a streaming tokenizer with one token of lookahead (so that
// hostile input never makes us materialize millions of tokens).
type lexer struct {
	src    string
	pos    int
	peeked bool
	pk     token
}

func newLexer(src string) *lexer { return &lexer{src: src} }

func (l *lexer) peek() token {
	if !l.peeked {
		l.pk = l.scan()
		l.peeked = true
	}
	return l.pk
}

func (l *lexer) next() token {
	if l.peeked {
		l.peeked = false
		return l.pk
	}
	return l.scan()
}

func isIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isIdentChar(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

func (l *lexer) scan() token {
	s := l.src
	for l.pos < len(s) {
		c := s[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' || c == 0:
			l.pos++
		case c == '#' || (c == '/' && l.pos+1 < len(s) && s[l.pos+1] == '/'):
			for l.pos < len(s) && s[l.pos] != '\n' {
				l.pos++
			}
		case c == '/' && l.pos+1 < len(s) && s[l.pos+1] == '*':
			l.pos += 2
			for l.pos < len(s) && !(s[l.pos] == '*' && l.pos+1 < len(s) && s[l.pos+1] == '/') {
				l.pos++
			}
			l.pos += 2
			if l.pos > len(s) {
				l.pos = len(s)
			}
		default:
			return l.scanToken()
		}
	}
	return token{kind: tEOF}
}

func (l *lexer) scanToken() token {
	s := l.src
	start := l.pos
	c := s[start]
	switch {
	case isIdentStart(c):
		l.pos++
		for l.pos < len(s) && isIdentChar(s[l.pos]) {
			l.pos++
		}
		return token{kind: tIdent, s: s[start:l.pos]}
	case c >= '0' && c <= '9':
		l.pos++
		if c == '0' && l.pos < len(s) && (s[l.pos] == 'x' || s[l.pos] == 'X') {
			l.pos++
			for l.pos < len(s) && isHexDigit(s[l.pos]) {
				l.pos++
			}
		} else {
			for l.pos < len(s) && (s[l.pos] >= '0' && s[l.pos] <= '9' || s[l.pos] == '.') {
				l.pos++
			}
		}
		// Keysym names such as 3270_Duplicate start with digits.
		if l.pos < len(s) && isIdentChar(s[l.pos]) {
			for l.pos < len(s) && isIdentChar(s[l.pos]) {
				l.pos++
			}
			return token{kind: tIdent, s: s[start:l.pos]}
		}
		return token{kind: tNum, s: s[start:l.pos]}
	case c == '"':
		l.pos++
		for l.pos < len(s) && s[l.pos] != '"' {
			if s[l.pos] == '\\' {
				l.pos++
			}
			l.pos++
		}
		end := l.pos
		if end > len(s) {
			end = len(s)
		}
		l.pos = end + 1
		if l.pos > len(s) {
			l.pos = len(s)
		}
		return token{kind: tString, s: s[start+1 : end]}
	case c == '<':
		// A key name runs to the next '>' (bounded); otherwise '<' is
		// punctuation.
		for i := start + 1; i < len(s) && i-start <= maxKeynameLen+1; i++ {
			if s[i] == '>' {
				l.pos = i + 1
				return token{kind: tKeyname, s: s[start+1 : i]}
			}
			if s[i] == '\n' || s[i] == '<' {
				break
			}
		}
	}
	l.pos++
	return token{kind: tPunct, c: c}
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// parseNum parses a decimal or 0x-hex integer token; ok is false for
// fractions, overflow and malformed numbers.
func parseNum(s string) (uint64, bool) {
	if len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		v, err := strconv.ParseUint(s[2:], 16, 32)
		return v, err == nil
	}
	v, err := strconv.ParseUint(s, 10, 32)
	return v, err == nil
}
