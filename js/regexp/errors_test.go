package regexp

import (
	"strings"
	"testing"
)

func TestSyntaxErrors(t *testing.T) {
	bad := []struct{ pat, flags, msg string }{
		{"(", "", "Unterminated group"},
		{"(?:a", "", "Unterminated group"},
		{")", "", "Unmatched ')'"},
		{"a)", "", "Unmatched ')'"},
		{"[", "", "Unterminated character class"},
		{"[a", "", "Unterminated character class"},
		{"a**", "", "Nothing to repeat"},
		{"a***", "", "Nothing to repeat"},
		{"?", "", "Nothing to repeat"},
		{"+", "", "Nothing to repeat"},
		{"*a", "", "Nothing to repeat"},
		{"a|*", "", "Nothing to repeat"},
		{"(*)", "", "Nothing to repeat"},
		{"{1}", "", "Nothing to repeat"},
		{"a{2,1}", "", "numbers out of order in {} quantifier"},
		{"a{2,1}", "u", "numbers out of order in {} quantifier"},
		{"\\", "", "\\ at end of pattern"},
		{"[b-a]", "", "Range out of order in character class"},
		{"[\\uffff-\\u0000]", "", "Range out of order in character class"},
		{"^*", "", "Nothing to repeat"},
		{"$+", "", "Nothing to repeat"},
		{"\\b*", "", "Nothing to repeat"},
		{"\\B{1}", "", "Nothing to repeat"},
		{"(?<=a)*", "", "Invalid quantifier"},
		{"(?<!a)+", "", "Invalid quantifier"},
		{"(?=a)*", "u", "Invalid quantifier"},
		{"(?!a){2}", "u", "Invalid quantifier"},
		{"(?a)", "", "Invalid group"},
		{"(?", "", "Invalid group"},
		{"(?<", "", "Invalid capture group name"},
		{"(?<>a)", "", "Invalid capture group name"},
		{"(?<1a>a)", "", "Invalid capture group name"},
		{"(?<a-b>a)", "", "Invalid capture group name"},
		{"(?<a\\uD801>.)", "", "Invalid capture group name"},
		{"(?<a\\u{110000}>.)", "", "Invalid Unicode escape"},
		{"(?<a>a)(?<a>b)", "", "Duplicate capture group name"},
		{"(?<a>a)|b(?<a>b)(?<a>c)", "", "Duplicate capture group name"},
		{"(?:(?<a>x)|(?<a>y))(?<a>z)", "", "Duplicate capture group name"},
		{"(?<a>x)(?:(?<a>y)|z)", "", "Duplicate capture group name"},
		{"(?<a>.)\\k", "", "Invalid named reference"},
		{"(?<a>.)\\k<b>", "", "Invalid named capture referenced"},
		{"\\k<a>", "u", "Invalid named capture referenced"},
		{"\\k", "u", "Invalid named reference"},
		{"(?<a>.)[\\k]", "", "Invalid escape"},
		{"\\2(a)", "u", "Invalid escape"},
		{"\\c", "u", "Invalid unicode escape"},
		{"\\c0", "u", "Invalid unicode escape"},
		{"[\\c0]", "u", "Invalid unicode escape"},
		{"\\-", "u", "Invalid escape"},
		{"\\a", "u", "Invalid escape"},
		{"\\z", "u", "Invalid escape"},
		{"\\x1", "u", "Invalid escape"},
		{"\\u12", "u", "Invalid Unicode escape"},
		{"\\u{110000}", "u", "Invalid Unicode escape"},
		{"\\u{}", "u", "Invalid Unicode escape"},
		{"\\u{12", "u", "Invalid Unicode escape"},
		{"\\00", "u", "Invalid decimal escape"},
		{"\\01", "u", "Invalid decimal escape"},
		{"[\\00]", "u", "Invalid class escape"},
		{"[\\1]", "u", "Invalid class escape"},
		{"\\8", "u", "Invalid escape"},
		{"[\\8]", "u", "Invalid class escape"},
		{"[\\a]", "u", "Invalid class escape"},
		{"[\\k]", "u", "Invalid class escape"},
		{"{", "u", "Lone quantifier brackets"},
		{"}", "u", "Lone quantifier brackets"},
		{"]", "u", "Lone quantifier brackets"},
		{"a{", "u", "Incomplete quantifier"},
		{"a{1", "u", "Incomplete quantifier"},
		{"a{,5}", "u", "Incomplete quantifier"},
		{"{1}", "u", "Nothing to repeat"},
		{"[\\d-a]", "u", "Invalid character class"},
		{"[a-\\w]", "u", "Invalid character class"},
		{"\\p{lu}", "u", "Invalid property name"},
		{"\\p{Lu=Lu}", "u", "Invalid property name"},
		{"\\p{General_Category}", "u", "Invalid property name"},
		{"\\p{Script}", "u", "Invalid property name"},
		{"\\p{Script=}", "u", "Invalid property name"},
		{"\\p{sc=latin}", "u", "Invalid property name"},
		{"\\p{Block=Basic_Latin}", "u", "Invalid property name"},
		{"\\p{InBasicLatin}", "u", "Invalid property name"},
		{"\\p{IsLatin}", "u", "Invalid property name"},
		{"\\p{Hyphen}", "u", "Invalid property name"},
		{"\\p{Other_Alphabetic}", "u", "Invalid property name"},
		{"\\p{ L}", "u", "Invalid property name"},
		{"\\pL", "u", "Invalid property name"},
		{"\\p", "u", "Invalid property name"},
		{"\\p{", "u", "Invalid property name"},
		{"\\p{L", "u", "Invalid property name"},
		{"[\\p{Foo}]", "u", "Invalid property name in character class"},
		{"\\p{RGI_Emoji}", "u", "Invalid property name"},
		{"\\P{RGI_Emoji}", "v", "Invalid property name"},
		{"[^\\p{RGI_Emoji}]", "v", "Negated character class may contain strings"},
		{"[^\\q{ab}]", "v", "Negated character class may contain strings"},
		{"[^[\\q{ab}]]", "v", "Negated character class may contain strings"},
		{"[a-z&&b]", "v", "Invalid set operation in character class"},
		{"[a&&&b]", "v", "Invalid character in character class"},
		{"[a&&b--c]", "v", "Invalid set operation in character class"},
		{"[a--b&&c]", "v", "Invalid set operation in character class"},
		{"[ab&&c]", "v", "Invalid set operation in character class"},
		{"[&&a]", "v", "Invalid set operation in character class"},
		{"[(]", "v", "Invalid character in character class"},
		{"[)]", "v", "Invalid character in character class"},
		{"[{]", "v", "Invalid character in character class"},
		{"[/]", "v", "Invalid character in character class"},
		{"[|]", "v", "Invalid character in character class"},
		{"[a-]", "v", "Invalid character in character class"},
		{"[a!!b]", "v", "Invalid set operation in character class"},
		{"[\\q{a(}]", "v", "Invalid character in character class"},
		{"[\\q{a]", "v", "Invalid character in character class"},
		{"[[a]", "v", "Unterminated character class"},
		{"[z-a]", "v", "Range out of order in character class"},
		{"[\\d-z]", "v", "Invalid character in character class"},
		{"(?ii:a)", "", "Repeated flag in modifiers"},
		{"(?i-i:a)", "", "Repeated flag in modifiers"},
		{"(?-:a)", "", "Invalid group"},
		{"(?x:a)", "", "Invalid group"},
		{"(?i)", "", "Invalid group"},
		{"(?i", "", "Invalid group"},
		{"(?<=", "", "Unterminated group"},
	}
	for _, c := range bad {
		f, err := ParseFlags(c.flags)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Compile(FromString(c.pat), f)
		if err == nil {
			t.Errorf("/%s/%s: expected error %q, got none", c.pat, c.flags, c.msg)
			continue
		}
		se, ok := err.(*SyntaxError)
		if !ok {
			t.Errorf("/%s/%s: error type %T", c.pat, c.flags, err)
			continue
		}
		if se.Message != c.msg {
			t.Errorf("/%s/%s: error %q, want %q", c.pat, c.flags, se.Message, c.msg)
		}
		if !strings.HasPrefix(se.Error(), "Invalid regular expression: /") {
			t.Errorf("bad Error() format: %q", se.Error())
		}
	}
}

func TestValidPatterns(t *testing.T) {
	good := []struct{ pat, flags string }{
		{"(?<a>x)|(?<a>y)", ""},
		{"(?:(?<a>x)|(?<a>y))|(?<a>z)", ""},
		{"(?<a>x)|(?:(?<a>y)|(?<a>z))", "u"},
		{"[\\-]", "u"},
		{"\\/", "u"},
		{"[\\/]", "u"},
		{"\\^\\$\\\\\\.\\*\\+\\?\\(\\)\\[\\]\\{\\}\\|", "u"},
		{"[\\p{L}]", "u"},
		{"\\p{Script_Extensions=Latin}", "u"},
		{"\\p{scx=Zinh}", "u"},
		{"[\\q{a|bc|}]", "v"},
		{"[^\\q{a|b}]", "v"},
		{"[[a-z]--\\q{a}]", "v"},
		{"[\\&\\!\\#\\%\\,\\:\\;\\<\\=\\>\\@\\`\\~]", "v"},
		{"[a&b]", "v"},
		{"[\\]\\[]", "v"},
		{"(?i-ms:a)", ""},
		{"(?ims:a)", ""},
		{"(?-ims:a)", ""},
		{"(?i:(?-i:a))", ""},
		{"\\k<a>(?<a>.)", ""},
		{"(?<\\u0061>.)\\k<a>", ""},
		{"a{1,2}?", "u"},
		{"x{0,0}", ""},
		{"[]", "v"},
		{"[^]", "v"},
		{"\\0", "u"},
		{"[\\0]", "u"},
		{"[\\b]", "v"},
		{"\\cA\\cz", "u"},
	}
	for _, c := range good {
		f, _ := ParseFlags(c.flags)
		if _, err := Compile(FromString(c.pat), f); err != nil {
			t.Errorf("/%s/%s: unexpected error %v", c.pat, c.flags, err)
		}
	}
}

func TestFlags(t *testing.T) {
	f, err := ParseFlags("dgimsuy")
	if err != nil || !f.HasIndices || !f.Global || !f.IgnoreCase || !f.Multiline || !f.DotAll || !f.Unicode || !f.Sticky || f.UnicodeSets {
		t.Fatalf("ParseFlags: %+v %v", f, err)
	}
	if f.String() != "dgimsuy" {
		t.Errorf("String() = %q", f.String())
	}
	for _, s := range []string{"gg", "x", "uv", "G", "ii", " "} {
		if _, err := ParseFlags(s); err == nil {
			t.Errorf("ParseFlags(%q) should fail", s)
		}
	}
	if f, err := ParseFlags("vgy"); err != nil || f.String() != "gvy" {
		t.Errorf("vgy: %v %q", err, f.String())
	}
	if _, err := Compile(FromString("a"), Flags{Unicode: true, UnicodeSets: true}); err == nil {
		t.Error("u+v should fail in Compile")
	}
}

func TestNestingLimit(t *testing.T) {
	for _, pat := range []string{
		strings.Repeat("(", 5000) + strings.Repeat(")", 5000),
		strings.Repeat("(?:", 5000) + strings.Repeat(")", 5000),
		strings.Repeat("(?=", 5000) + strings.Repeat(")", 5000),
	} {
		_, err := Compile(FromString(pat), Flags{})
		if err == nil || !strings.Contains(err.Error(), "too large") {
			t.Errorf("expected too-large error, got %v", err)
		}
	}
	_, err := Compile(FromString(strings.Repeat("[", 5000)+strings.Repeat("]", 5000)), Flags{UnicodeSets: true})
	if err == nil {
		t.Error("expected error for deep v-mode classes")
	}
	// Moderate nesting works.
	pat := strings.Repeat("(", 200) + "a" + strings.Repeat(")", 200)
	re, err := Compile(FromString(pat), Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if m := re.Exec(FromString("a"), 0); m == nil || len(m.Indices) != 201 || m.Indices[200] != [2]int{0, 1} {
		t.Errorf("deep group match failed: %+v", m)
	}
}
