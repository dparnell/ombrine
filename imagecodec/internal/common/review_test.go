package common

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// opaque hides the concrete image type so that ToRGBA takes its generic
// per-pixel path.
type opaque struct{ m image.Image }

func (o opaque) ColorModel() color.Model { return o.m.ColorModel() }
func (o opaque) Bounds() image.Rectangle { return o.m.Bounds() }
func (o opaque) At(x, y int) color.Color { return o.m.At(x, y) }

// TestReviewToRGBAFastPaths: every fast path of ToRGBA (including the
// 16-bit ones added by the security review, see
// TestReviewDecodeAll16BitCost in the parent package) must produce exactly
// what the generic path produces, for images with non-zero origins and
// strides larger than the row.
func TestReviewToRGBAFastPaths(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	rect := image.Rect(3, 5, 3+37, 5+19)
	fill := func(pix []byte) {
		r.Read(pix)
		// Make the extremes common.
		for i := 0; i < len(pix); i += 1 + r.Intn(5) {
			pix[i] = []byte{0, 0xff, 0x80, 1}[r.Intn(4)]
		}
	}
	pal := make(color.Palette, 200)
	for i := range pal {
		pal[i] = color.NRGBA{uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256))}
	}
	imgs := map[string]image.Image{}
	g16 := image.NewGray16(rect)
	fill(g16.Pix)
	imgs["Gray16"] = g16
	r64 := image.NewRGBA64(rect)
	fill(r64.Pix)
	// RGBA64 holds premultiplied samples: keep color <= alpha.
	for i := 0; i < len(r64.Pix); i += 8 {
		r64.Pix[i+6], r64.Pix[i+7] = 0xff, 0xff
	}
	imgs["RGBA64"] = r64
	n64 := image.NewNRGBA64(rect)
	fill(n64.Pix)
	imgs["NRGBA64"] = n64
	n8 := image.NewNRGBA(rect)
	fill(n8.Pix)
	imgs["NRGBA"] = n8
	g8 := image.NewGray(rect)
	fill(g8.Pix)
	imgs["Gray"] = g8
	p8 := image.NewPaletted(rect, pal)
	for i := range p8.Pix {
		p8.Pix[i] = uint8(r.Intn(len(pal)))
	}
	imgs["Paletted"] = p8
	// Sub-images: stride larger than the row, Pix not starting at the row.
	sub := image.Rect(7, 9, 30, 20)
	imgs["Gray16/sub"] = g16.SubImage(sub)
	imgs["RGBA64/sub"] = r64.SubImage(sub)
	imgs["NRGBA64/sub"] = n64.SubImage(sub)
	imgs["NRGBA/sub"] = n8.SubImage(sub)
	imgs["Gray/sub"] = g8.SubImage(sub)
	imgs["Paletted/sub"] = p8.SubImage(sub)
	for name, m := range imgs {
		fast := ToRGBA(m)
		slow := ToRGBA(opaque{m})
		if fast.Rect != slow.Rect || fast.Rect.Min != (image.Point{}) || fast.Rect.Size() != m.Bounds().Size() {
			t.Errorf("%s: bounds %v vs %v", name, fast.Rect, slow.Rect)
			continue
		}
		if !bytes.Equal(fast.Pix, slow.Pix) {
			for i := range fast.Pix {
				if fast.Pix[i] != slow.Pix[i] {
					t.Errorf("%s: byte %d: fast %d, generic %d", name, i, fast.Pix[i], slow.Pix[i])
					break
				}
			}
		}
	}
}
