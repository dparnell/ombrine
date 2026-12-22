package html

import (
	"strings"
	"testing"
)

func BenchmarkDeepDivs(b *testing.B) {
	in := strings.Repeat("<div>", 100000) + "x"
	for i := 0; i < b.N; i++ {
		ParseString(in, ParseOptions{})
	}
}

func BenchmarkTypicalPage(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html><html><head><title>T</title><style>p{color:red}</style></head><body>")
	for i := 0; i < 2000; i++ {
		sb.WriteString(`<div class="item" id="i`)
		sb.WriteString(strings.Repeat("1", i%5+1))
		sb.WriteString(`"><p>Some <b>bold</b> and <a href="/x?a=1&amp;b=2">link</a> text &copy; 2024</p><ul><li>one<li>two</ul><table><tr><td>cell<td>cell</table></div>`)
	}
	sb.WriteString("</body></html>")
	in := sb.String()
	b.SetBytes(int64(len(in)))
	for i := 0; i < b.N; i++ {
		ParseString(in, ParseOptions{})
	}
}
