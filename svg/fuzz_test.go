package svg

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"browser/xml"
)

func FuzzPathData(f *testing.F) {
	for _, s := range []string{
		"M10 10 L20 20", "m0 0a1 1 0 00 1 1", "M0,0 C1,1 2,2 3,3 S5 5 6 6 Q1 1 2 2 T 4 4 z",
		"M.5.5.5.5", "M1e1-1e-1h1v1H0V0z", "M0 0 A 0 0 0 1 1 10 10", "M 0 0 L", "Z", "M0 0 z 1",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, d string) {
		pd := parsePathData(d)
		if pd == nil || pd.path == nil {
			t.Fatal("nil path")
		}
		markerVertices(pd.segs)
		if pd.errAt > len(d) {
			t.Fatalf("errAt %d beyond input", pd.errAt)
		}
	})
}

func FuzzTransform(f *testing.F) {
	for _, s := range []string{"translate(1 2) scale(3) rotate(4 5 6) skewX(7) skewY(8) matrix(1 2 3 4 5 6)", "rotate(", ",", "scale(1e400)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		m, ok := parseTransform(s)
		if ok && !matrixFinite(m) {
			t.Fatalf("non-finite matrix %v", m)
		}
		ParseAspect(s)
		parseViewBox(s)
		parseLengthList(s)
	})
}

// FuzzRenderDocument renders small documents onto a small canvas. Each
// input must finish quickly.
func FuzzRenderDocument(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.svg")
	for _, fn := range files {
		if b, err := os.ReadFile(fn); err == nil && len(b) < 8192 {
			f.Add(b)
		}
	}
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><use href="#a"/><g id="a"><use href="#a"/></g></svg>`))
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><filter id="f"><feGaussianBlur stdDeviation="9"/></filter><text filter="url(#f)" x="1" y="9">a<tspan dy="2">b</tspan></text></svg>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 16<<10 {
			return
		}
		doc, _ := xml.ParseBytes(data, xml.Options{})
		start := time.Now()
		RenderDocument(doc, 64, 64, nil)
		if d := time.Since(start); d > 10*time.Second {
			t.Fatalf("render took %v", d)
		}
	})
}
