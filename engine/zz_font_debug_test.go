package engine

import (
	"strings"
	"testing"
)

// Web font sources that fail to load or decode fall back to the next
// source and never keep the load event waiting.
func TestWebFontSourceFallback(t *testing.T) {
	for _, f := range []string{"woff2", "woff", "truetype", "opentype", ""} {
		if !fontFormatOK(f) {
			t.Errorf("format %q rejected", f)
		}
	}
	if fontFormatOK("embedded-opentype") || fontFormatOK("svg") {
		t.Errorf("unsupported formats accepted")
	}
	s := newServer(t, map[string]string{
		"/p": `<style>@font-face { font-family: X; src: url(/missing.woff2) format("woff2"), url(/garbage.ttf), url(/x.eot) format("embedded-opentype"); }
body { font-family: X, sans-serif }</style><p>text</p>`,
		"/garbage.ttf": "not a font",
	})
	tp := newTestPage(t, false)
	tp.load(s.URL + "/p")
	tp.do(func(d *Doc) {
		if !d.Loaded() {
			t.Errorf("load blocked by failed font")
		}
	})
	var reqs []string
	for _, r := range s.requests() {
		if strings.Contains(r, "missing") || strings.Contains(r, "garbage") || strings.Contains(r, ".eot") {
			reqs = append(reqs, r)
		}
	}
	if len(reqs) != 2 || !strings.Contains(reqs[0], "missing.woff2") || !strings.Contains(reqs[1], "garbage.ttf") {
		t.Errorf("font requests %v", reqs)
	}
}
