package text

import "testing"

// Go fonts carry no kerning data, so kerning is checked with installed
// system fonts (GPOS or kern table via sfnt).
func TestKerningSystemFonts(t *testing.T) {
	db := NewFontDB()
	tested := 0
	for _, fam := range []string{"DejaVu Sans", "Liberation Sans", "DejaVu Serif", "Noto Sans"} {
		f := db.Match([]string{fam}, 400, StyleNormal, 100)
		if f.Family() != fam {
			continue
		}
		tested++
		plain := Shape(f, 20, "AVATAR", ShapeOptions{NoKerning: true}).Width()
		kerned := Shape(f, 20, "AVATAR", ShapeOptions{}).Width()
		if !(kerned < plain-1) {
			t.Errorf("%s: no kerning (%v vs %v)", fam, kerned, plain)
		}
	}
	if tested == 0 {
		t.Skip("no kerned system fonts installed")
	}
}
