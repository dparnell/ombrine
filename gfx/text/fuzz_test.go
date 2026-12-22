package text

import (
	"testing"

	"golang.org/x/image/font/gofont/gomono"
)

// FuzzFontParse feeds arbitrary bytes through font parsing, metrics, cmap
// coverage and glyph loading: fonts are untrusted (web fonts).
func FuzzFontParse(f *testing.F) {
	f.Add(gomono.TTF[:2048])
	f.Add(gomono.TTF)
	f.Add([]byte("wOF2\x00\x01\x00\x00"))
	f.Add([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x00\x00\x00\x0c"))
	f.Fuzz(func(t *testing.T, data []byte) {
		db := NewFontDB()
		db.SetSystemFontDirs(nil)
		face, err := db.AddWebFont("F", data, WebFontDescriptor{})
		if err != nil {
			return
		}
		face.Metrics()
		for _, r := range "Ag€日\U0001F600" {
			g, _ := face.GlyphIndex(r)
			face.Advance(g)
			face.GlyphPath(g)
			face.Kern(g, g+1)
		}
		for g := GlyphID(0); g < 64; g++ {
			face.GlyphPath(g)
		}
		Shape(db.Match([]string{"F"}, 400, StyleNormal, 100), 12, "Hello, wörld", ShapeOptions{})
	})
}

func FuzzCmapCoverage(f *testing.F) {
	f.Add([]byte{0, 4, 0, 32, 0, 0, 0, 4, 0, 2, 0, 0, 0, 0, 0xff, 0xff})
	f.Add([]byte{0, 12, 0, 0, 0, 0, 0, 40, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 32, 0, 0, 0, 126, 0, 0, 0, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		rr, err := parseCmapSubtable(data)
		if err == nil {
			rr.contains('A')
		}
	})
}
