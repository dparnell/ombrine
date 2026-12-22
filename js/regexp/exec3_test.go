package regexp

import "testing"

var execCases3 = []execCase{
	// quantifiers on astral characters
	{"^\U0001F600{2}$", "u", "\U0001F600\U0001F600", 0, w("\U0001F600\U0001F600")},
	{"^\U0001F600{2}$", "", "\U0001F600\U0001F600", 0, nil},
	{"^\\u{1F600}+$", "u", "\U0001F600\U0001F600", 0, w("\U0001F600\U0001F600")},
	{"^[\U0001F600-\U0001F64F]*?$", "u", "\U0001F600\U0001F601", 0, w("\U0001F600\U0001F601")},
	{"(?<=\U0001F600{2})x", "u", "\U0001F600\U0001F600x", 0, w("x")},
	// nested lookarounds and atomicity
	{"(?=(a+?))(\\1b)", "", "aaab", 0, w("ab", "a", "ab")},
	{"(?=(a+))(\\1b)?", "", "aaab", 0, w("aaab", "aaa", "aaab")},
	{"(?!(?!a)a)a", "", "a", 0, w("a")},
	{"(?!(?=(a))b)a\\1", "", "aa", 0, w("a", U)},
	{"(?=(?<=(a))b)", "", "ab", 0, w("", "a")},
	{"(?<!(?=a)b)c", "", "bc", 0, w("c")},
	{"(?<=(?<!b)a)c", "", "bac", 0, nil},
	{"(?<=(?<!b)a)c", "", "xac", 0, w("c")},
	{"(?<=b(?<!b)a)c", "", "bac", 0, nil},
	{"(?:(?=(\\w))\\w)+", "", "ab", 0, w("ab", "b")},
	{"(?:a(?=(b)))+", "", "ab", 0, w("a", "b")},
	// alternatives inside quantifiers with captures
	{"(?:(a)|(b)|(c))+", "", "abc", 0, w("abc", U, U, "c")},
	{"(?:(a)|(b)|(c)){2}", "", "ab", 0, w("ab", U, "b", U)},
	{"((a)|(b))*?c", "", "abc", 0, w("abc", "b", U, "b")},
	{"(?:(x)|y)*\\1", "", "xyx", 0, w("xy", U)},
	// many groups
	{"(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)(k)\\11", "", "abcdefghijkk", 0, w("abcdefghijkk", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k")},
	{"(a)\\11", "", "a\t", 0, w("a\t", "a")},
	// group names: escapes & unicode
	{"(?<\u00e9>.)\\k<\u00e9>", "", "xx", 0, w("xx", "x")},
	{"(?<\\u{e9}>.)\\k<\\u00e9>", "", "xx", 0, w("xx", "x")},
	{"(?<a\u200d>.)", "", "x", 0, w("x", "x")},
	// classes with escapes in non-u
	{"[\\x41-\\x43]+", "", "ABCD", 0, w("ABC")},
	{"[\\u0041-\\u0043]+", "", "ABCD", 0, w("ABC")},
	{"[\\0-\\x02]+", "", "\x00\x01\x02\x03", 0, w("\x00\x01\x02")},
	{"[\\b-\\n]+", "", "\b\t\n\v", 0, w("\b\t\n")},
	{"[.]", "", "a.", 0, w(".")},
	{"[$^]+", "", "a$^", 0, w("$^")},
	{"[\\^]", "", "^", 0, w("^")},
	{"[^^]", "", "^a", 0, w("a")},
	// ignoreCase with backrefs to different case
	{"(a)\\1", "iu", "aA", 0, w("aA", "a")},
	{"(\u00df)\\1", "iu", "\u00df\u1e9e", 0, w("\u00df\u1e9e", "\u00df")},
	{"(\u00df)\\1", "i", "\u00df\u1e9e", 0, nil},
	{"(?<=\\1(a))b", "i", "Aab", 0, w("b", "a")},
	// sticky with alternation / quantifiers
	{"a+", "y", "aab", 0, w("aa")},
	{"b+", "y", "aab", 2, w("b")},
	{"(?:a|b)", "y", "cab", 0, nil},
	// dotAll / multiline combined
	{"^.+$", "ms", "ab\ncd", 0, w("ab\ncd")},
	{"^.+$", "m", "ab\ncd", 3, w("cd")},
	// v-mode case folding with strings
	{"[\\q{AB}]", "vi", "ab", 0, w("ab")},
	{"[\\q{\u00df}--\\q{\u1e9e}]", "vi", "\u00df", 0, nil},
	{"[[a-z]--\\q{A}]", "vi", "a", 0, nil},
	{"[[a-z]--\\q{A}]", "v", "a", 0, w("a")},
}

func TestExec3(t *testing.T) {
	for _, c := range execCases3 {
		got, err := execStrings(t, c.pat, c.flags, c.in, c.start)
		if err != nil {
			t.Errorf("/%s/%s: unexpected error %v", c.pat, c.flags, err)
			continue
		}
		if fmtRes(got) != fmtRes(c.want) {
			t.Errorf("/%s/%s.exec(%q @%d) = %s, want %s", c.pat, c.flags, c.in, c.start, fmtRes(got), fmtRes(c.want))
		}
	}
}
