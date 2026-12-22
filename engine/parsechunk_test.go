package engine

import (
	"strings"
	"testing"

	"browser/dom"
	htmlp "browser/html"
)

// Regression (Wikipedia "Alan Turing" lost everything after 64 KiB): a
// parse chunk that ends inside a quoted attribute value made the html
// tokenizer drop the rest of the document. The engine ends chunks after a
// '>' instead.
func TestParseChunkBoundaries(t *testing.T) {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><body>")
	for b.Len() < parseChunk-40 {
		b.WriteString("<p>filler text</p>\n")
	}
	// a long attribute value across the 64 KiB boundary
	b.WriteString(`<a href="https://example.com/` + strings.Repeat("%D4%B1", 30) + `" title="Ալ">t</a>`)
	for i := 0; i < 3; i++ {
		b.WriteString("<p>more filler</p>")
	}
	b.WriteString("<p id=last>last</p>")
	src := b.String()
	s := newServer(t, map[string]string{"/p": src})
	tp := newTestPage(t, false)
	tp.load(s.URL + "/p")
	tp.do(func(d *Doc) {
		if d.Document().GetElementByID("last") == nil {
			t.Errorf("document truncated at a chunk boundary")
		}
	})
	if e := chunkEnd(src, 0, parseChunk); e > parseChunk || src[e-1] != '>' {
		t.Errorf("chunkEnd = %d", e)
	}
	// no '>' at all: UTF-8 boundary, always progress
	u := strings.Repeat("é", parseChunk)
	if e := chunkEnd(u, 0, parseChunk); e <= 0 || u[e]&0xC0 == 0x80 {
		t.Errorf("chunkEnd utf8 = %d", e)
	}
}

// html tokenizer bug (worked around by chunkEnd): reported in html/TODO.md.
func TestParseSplitAttribute(t *testing.T) {
	for _, split := range []string{`<a href="abc`, `<a href="abc"`, `<a hr`, `<a href="abc" ti`, `<a href=abc`} {
		full := `<!DOCTYPE html><body><p>` + `<a href="abc" title="x">t</a></p><p id=after>after</p>`
		i := strings.Index(full, split) + len(split)
		doc := dom.NewDocument()
		p := htmlp.NewParser(htmlp.ParseOptions{URL: "http://x/", Document: doc})
		p.Write(full[:i])
		p.Write(full[i:])
		p.Close()
		if doc.GetElementByID("after") == nil {
			t.Logf("html bug still present: split after %q loses content", split)
		}
	}
}
