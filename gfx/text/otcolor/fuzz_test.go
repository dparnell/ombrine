package otcolor

import (
	"os"
	"testing"
)

func seedTables(f *testing.F, path, tag string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if t := tables(f, b)[tag]; t != nil {
		f.Add(t)
	}
}

func FuzzCOLR(f *testing.F) {
	seedTables(f, "../testdata/colrv0.ttf", "COLR")
	seedTables(f, "../testdata/colrv1.ttf", "COLR")
	f.Add(deepChain(3))
	f.Add(deepChain(70))
	f.Add([]byte{0, 1, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		exerciseCOLR(b)
	})
}

func FuzzCPAL(f *testing.F) {
	seedTables(f, "../testdata/colrv0.ttf", "CPAL")
	f.Add([]byte{0, 1, 0, 2, 0, 2, 0, 4, 0, 0, 0, 24, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := ParseCPAL(b)
		if err != nil {
			return
		}
		for i := 0; i < 4; i++ {
			p.Color(0, i)
			p.Color(1, i)
		}
	})
}

func FuzzCBDT(f *testing.F) {
	for _, c := range []struct{ idx, img int }{{1, 17}, {2, 19}, {3, 18}, {4, 17}, {5, 19}} {
		cblc, cbdt := buildCB(20, c.idx, c.img, []int{3, 4, 9})
		f.Add(cblc, cbdt)
	}
	if b, err := os.ReadFile(notoEmoji); err == nil {
		tb := tables(f, b)
		if cblc, cbdt := tb["CBLC"], tb["CBDT"]; cblc != nil && cbdt != nil {
			if len(cblc) > 1<<14 {
				cblc = cblc[:1<<14]
			}
			if len(cbdt) > 1<<14 {
				cbdt = cbdt[:1<<14]
			}
			f.Add(cblc, cbdt)
		}
	}
	f.Fuzz(func(t *testing.T, cblc, cbdt []byte) {
		tab, err := ParseCBDT(cblc, cbdt)
		if err != nil {
			return
		}
		tab.Strikes()
		for g := uint16(0); g < 16; g++ {
			tab.Has(g)
			tab.Glyph(g, 12)
			tab.Glyph(g, 200)
		}
	})
}

func FuzzSbix(f *testing.F) {
	f.Add(buildSbix(4, 40, map[int][]byte{
		1: sbixGlyph(2, 3, "png ", tinyPNG),
		2: sbixGlyph(0, 0, "dupe", []byte{0, 1}),
		3: sbixGlyph(0, 0, "dupe", []byte{0, 3}),
	}), uint16(4))
	f.Fuzz(func(t *testing.T, b []byte, n uint16) {
		tab, err := ParseSbix(b, int(n))
		if err != nil {
			return
		}
		for g := uint16(0); g < 8; g++ {
			tab.Has(g)
			tab.Glyph(g, 20)
		}
	})
}
