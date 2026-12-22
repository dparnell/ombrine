package html

import (
	"strings"
	"testing"

	"browser/dom"
)

// Regression: a Write chunk ending inside a quoted attribute value (or any
// other point inside a tag) must not lose the rest of the document.
func TestWriteSplitAnywhere(t *testing.T) {
	for _, src := range splitSources {
		checkSplits(t, src)
	}
}

var splitSources = []string{
	`<!DOCTYPE html><html><head><title>T</title><script>var a = "</p>";</script></head><body><p class=x><a href="abc&amp;d" title='y z'>t&eacute;xt</a><!-- c --></p><table><tr><td>1</td></tr></table><p id=after>after</p></body></html>`,
	`<!doctype html><body><div data-x="a&lt;b&#x41;&notin;c" data-y='&amp' z=unq&amp;uoted w=a&b>x&nbsp;&#169;&copy y</div><script><!--<script>a="</script>"--></script><svg><![CDATA[a<b]]><rect fill="red"/></svg><textarea>&lt;x</textarea><style>p{a:"</p>"}</style><p id=after>after</p>`,
}

func checkSplits(t *testing.T, src string) {
	t.Helper()
	want := func() string {
		d := ParseString(src, ParseOptions{})
		return Serialize(d.DocumentElement())
	}()
	old := recoverPanics
	recoverPanics = false
	defer func() { recoverPanics = old }()
	for i := 1; i < len(src); i++ {
		doc := dom.NewDocument()
		p := NewParser(ParseOptions{Document: doc})
		p.Write(src[:i])
		p.Write(src[i:])
		p.Close()
		got := Serialize(doc.DocumentElement())
		if got != want {
			t.Fatalf("split at %d (%q|%q):\n got %s\nwant %s", i, src[max(0, i-10):i], src[i:min(len(src), i+10)], got, want)
		}
		if !strings.Contains(got, `id="after"`) {
			t.Fatalf("split at %d lost content", i)
		}
	}
}
