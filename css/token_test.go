package css

import (
	"fmt"
	"strings"
	"testing"
)

func tokSummary(toks []Token) string {
	var parts []string
	for _, t := range toks {
		var s string
		switch t.Type {
		case IdentToken:
			s = "ident(" + t.Value + ")"
		case FunctionToken:
			s = "func(" + t.Value + ")"
		case AtKeywordToken:
			s = "at(" + t.Value + ")"
		case HashToken:
			s = fmt.Sprintf("hash(%s,%v)", t.Value, t.HashID)
		case StringToken:
			s = "str(" + t.Value + ")"
		case BadStringToken:
			s = "badstr"
		case URLToken:
			s = "url(" + t.Value + ")"
		case BadURLToken:
			s = "badurl"
		case DelimToken:
			s = "delim(" + t.Value + ")"
		case NumberToken:
			s = fmt.Sprintf("num(%v,%v)", t.Num, t.IsInt)
		case PercentageToken:
			s = fmt.Sprintf("pct(%v)", t.Num)
		case DimensionToken:
			s = fmt.Sprintf("dim(%v,%s)", t.Num, t.Unit)
		case UnicodeRangeToken:
			s = fmt.Sprintf("ur(%X-%X)", t.RangeStart, t.RangeEnd)
		case WhitespaceToken:
			s = "ws"
		case CDOToken:
			s = "CDO"
		case CDCToken:
			s = "CDC"
		case ColonToken:
			s = ":"
		case SemicolonToken:
			s = ";"
		case CommaToken:
			s = ","
		case LeftBracketToken:
			s = "["
		case RightBracketToken:
			s = "]"
		case LeftParenToken:
			s = "("
		case RightParenToken:
			s = ")"
		case LeftBraceToken:
			s = "{"
		case RightBraceToken:
			s = "}"
		case EOFToken:
			continue
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestTokenizer(t *testing.T) {
	tests := []struct{ in, want string }{
		{"foo", "ident(foo)"},
		{"-foo --bar -", "ident(-foo) ws ident(--bar) ws delim(-)"},
		{"rgb(", "func(rgb)"},
		{"@media", "at(media)"},
		{"#abc #1a", "hash(abc,true) ws hash(1a,false)"},
		{`"a\"b" 'c'`, `str(a"b) ws str(c)`},
		{"\"abc\ndef", "badstr ws ident(def)"},
		{"url(foo.png)", "url(foo.png)"},
		{"url(  foo.png  )", "url(foo.png)"},
		{`url("foo.png")`, "func(url) str(foo.png) )"},
		{"url(foo bar)", "badurl"},
		{"url(a(b)", "badurl"},
		{"12 1.5 -3 +4 .5 1e3 1E-2", "num(12,true) ws num(1.5,false) ws num(-3,true) ws num(4,true) ws num(0.5,false) ws num(1000,false) ws num(0.01,false)"},
		{"10px 50% 2.5em 1e3x", "dim(10,px) ws pct(50) ws dim(2.5,em) ws dim(1000,x)"},
		{"1e", "dim(1,e)"},
		{"/* comment */a/**/b", "ident(a) ident(b)"},
		{"/* unterminated", ""},
		{"<!-- -->", "CDO ws CDC"},
		{"a:b;c,d", "ident(a) : ident(b) ; ident(c) , ident(d)"},
		{"[](){}", "[ ] ( ) { }"},
		{`\66oo`, "ident(foo)"},
		{`\31 23`, "ident(123)"},
		{`a\ b`, "ident(a b)"},
		{"\\0", "ident(\uFFFD)"},
		{"\\110000", "ident(\uFFFD)"},
		{"a\x00b", "ident(a\uFFFDb)"},
		{"\r\n", "ws"},
		{"--", "ident(--)"},
		{"-->", "CDC"},
		{"\\\n", "delim(\\) ws"},
		{"u+0-7f", "ident(u) num(0,true) dim(-7,f)"},
		{"100%;", "pct(100) ;"},
		{"1.e2", "num(1,true) delim(.) ident(e2)"},
	}
	for _, tt := range tests {
		got := tokSummary(Tokenize(tt.in))
		if got != tt.want {
			t.Errorf("Tokenize(%q)\n got  %s\n want %s", tt.in, got, tt.want)
		}
	}
}

func TestTokenizerUnicodeRange(t *testing.T) {
	tests := []struct{ in, want string }{
		{"U+26", "ur(26-26)"},
		{"u+0-7F", "ur(0-7F)"},
		{"U+0025-00FF", "ur(25-FF)"},
		{"U+4??", "ur(400-4FF)"},
		{"U+0-10FFFF", "ur(0-10FFFF)"},
	}
	for _, tt := range tests {
		tk := NewTokenizerOpts(tt.in, TokenizerOptions{UnicodeRange: true})
		var toks []Token
		for {
			x := tk.Next()
			if x.Type == EOFToken {
				break
			}
			toks = append(toks, x)
		}
		if got := tokSummary(toks); got != tt.want {
			t.Errorf("%q: got %s want %s", tt.in, got, tt.want)
		}
	}
	r := parseUnicodeRanges("U+0-7F, U+590-5FF")
	if len(r) != 2 || r[1].Lo != 0x590 || r[1].Hi != 0x5FF {
		t.Errorf("parseUnicodeRanges: %v", r)
	}
}

func TestNumberOverflowNoPanic(t *testing.T) {
	toks := Tokenize("1e999999 -1e999999px 99999999999999999999999999999999999999999%")
	for _, tk := range toks {
		if tk.Type == NumberToken || tk.Type == DimensionToken || tk.Type == PercentageToken {
			if tk.Num != tk.Num { // NaN
				t.Errorf("NaN number")
			}
		}
	}
}

func TestSerializeIdentString(t *testing.T) {
	tests := []struct{ in, want string }{
		{"foo", "foo"},
		{"1a", `\31 a`},
		{"-1a", `-\31 a`},
		{"a b", `a\ b`},
		{"-", `\-`},
		{"--x", "--x"},
	}
	for _, tt := range tests {
		if got := SerializeIdent(tt.in); got != tt.want {
			t.Errorf("SerializeIdent(%q) = %q want %q", tt.in, got, tt.want)
		}
	}
	if got := SerializeString(`a"b\` + "\n"); got != `"a\"b\\\a "` {
		t.Errorf("SerializeString = %s", got)
	}
}

func TestFormatNumber(t *testing.T) {
	tests := map[float64]string{0: "0", 1: "1", -1.5: "-1.5", 0.1234567: "0.123457", 1e21: "1000000000000000000000", 100: "100", 1.0 / 3: "0.333333"}
	for in, want := range tests {
		if got := FormatNumber(in); got != want {
			t.Errorf("FormatNumber(%v) = %q want %q", in, got, want)
		}
	}
}
