package ot

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// testFont is a FontFuncs over x/image/font/sfnt for tests.
type testFont struct {
	f    *sfnt.Font
	buf  sfnt.Buffer
	upem float64
	ot   *Font
	raw  []byte
}

func rawTable(data []byte, idx int, tag string) []byte {
	off := 0
	if string(data[:4]) == "ttcf" {
		off = int(binary.BigEndian.Uint32(data[12+4*idx:]))
	}
	n := int(binary.BigEndian.Uint16(data[off+4:]))
	for i := 0; i < n; i++ {
		r := off + 12 + 16*i
		if string(data[r:r+4]) == tag {
			o := binary.BigEndian.Uint32(data[r+8:])
			l := binary.BigEndian.Uint32(data[r+12:])
			return data[o : o+l]
		}
	}
	return nil
}

func loadTestFont(t testing.TB, path string, idx int) *testFont {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("font %s not installed", path)
	}
	var f *sfnt.Font
	if string(data[:4]) == "ttcf" {
		c, err := sfnt.ParseCollection(data)
		if err != nil {
			t.Fatal(err)
		}
		f, err = c.Font(idx)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		f, err = sfnt.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
	}
	tf := &testFont{f: f, upem: float64(f.UnitsPerEm()), raw: data}
	tf.ot = New(rawTable(data, idx, "GDEF"), rawTable(data, idx, "GSUB"), rawTable(data, idx, "GPOS"))
	return tf
}

func (t *testFont) NominalGlyph(r rune) (uint16, bool) {
	g, err := t.f.GlyphIndex(&t.buf, r)
	return uint16(g), err == nil && g != 0
}

func (t *testFont) Advance(g uint16) float64 {
	a, err := t.f.GlyphAdvance(&t.buf, sfnt.GlyphIndex(g), fixed.Int26_6(t.f.UnitsPerEm()), font.HintingNone)
	if err != nil {
		return 0
	}
	return float64(a)
}

func (t *testFont) name(g uint16) string {
	n, err := t.f.GlyphName(&t.buf, sfnt.GlyphIndex(g))
	if err != nil || n == "" {
		return fmt.Sprintf("gid%d", g)
	}
	return n
}

func (t *testFont) shape(s string, p Params) *Buffer {
	b := &Buffer{}
	for i, r := range s {
		b.AddRune(r, i)
	}
	if err := t.ot.Shape(t, b, p); err != nil {
		panic(err)
	}
	return b
}

// hbFormat renders a shaped buffer like hb-shape: [name=cluster+adv|...]
// with offsets @x,y when non-zero.
func (t *testFont) hbFormat(b *Buffer) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, g := range b.Info {
		if i > 0 {
			sb.WriteByte('|')
		}
		p := b.Pos[i]
		fmt.Fprintf(&sb, "%s=%d", t.name(g.Glyph), g.Cluster)
		if p.XOffset != 0 || p.YOffset != 0 {
			fmt.Fprintf(&sb, "@%d,%d", int(round(p.XOffset)), int(round(p.YOffset)))
		}
		fmt.Fprintf(&sb, "+%d", int(round(p.XAdvance)))
	}
	sb.WriteByte(']')
	return sb.String()
}

func round(v float64) float64 {
	if v < 0 {
		return -float64(int(-v + 0.5))
	}
	return float64(int(v + 0.5))
}
