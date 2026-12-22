package xml

import (
	"strings"
	"testing"
	"time"
)

// TestPathologicalTiming checks that inputs designed to trigger quadratic
// behavior finish quickly.
func TestPathologicalTiming(t *testing.T) {
	ns := strings.Builder{}
	for i := 0; i < 1000; i++ {
		ns.WriteString(` xmlns:p` + itoa(i) + `="urn:` + itoa(i) + `"`)
	}
	prefAttrs := strings.Builder{}
	for i := 0; i < 1000; i++ {
		prefAttrs.WriteString(` p` + itoa(i) + `:a="1"`)
	}
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"many bindings, many elements", `<r` + ns.String() + `>` + strings.Repeat(`<p5:x/>`, 200000) + `</r>`, true},
		{"many prefixed attrs", `<r` + ns.String() + `>` + strings.Repeat(`<x`+prefAttrs.String()+`/>`, 50) + `</r>`, true},
		{"deep nesting with declarations", strings.Repeat(`<a xmlns:q="urn:q" xmlns="urn:d">`, 500) + strings.Repeat(`</a>`, 500), true},
		{"long text with brackets", `<a>` + strings.Repeat("]] ]", 1<<20) + `</a>`, true},
		{"long attribute with refs", `<a b="` + strings.Repeat("&amp;&#10;x", 50000) + `"/>`, true},
		{"many top-level comments", `<a/>` + strings.Repeat(`<!--c-->`, 200000), true},
		{"undeclared refs with external subset", `<!DOCTYPE a SYSTEM "x"><a>` + strings.Repeat("&u;", 300000) + `</a>`, true},
		{"many entity declarations", `<!DOCTYPE a [` + strings.Repeat(`<!ENTITY e "x">`, 200000) + `]><a>&e;</a>`, true},
		{"huge name", `<` + strings.Repeat("n", 8<<20) + `/>`, false},
		{"unterminated comment", `<a><!--` + strings.Repeat("-x", 4<<20), false},
	}
	for _, tc := range cases {
		start := time.Now()
		_, err := ParseString(tc.in, Options{})
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s: took %v", tc.name, d)
		}
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}
