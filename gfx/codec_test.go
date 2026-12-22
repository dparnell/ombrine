package gfx

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

// Encoders from the stdlib are only used to produce trusted test inputs;
// decoding goes through imagecodec.

func encodedSamples(t testing.TB) map[string][]byte {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{uint8(x * 16), uint8(y * 32), 200, uint8(255 - x*8)})
		}
	}
	out := map[string][]byte{}
	var b bytes.Buffer
	png.Encode(&b, src)
	out["png"] = append([]byte(nil), b.Bytes()...)
	b.Reset()
	jpeg.Encode(&b, src, &jpeg.Options{Quality: 90})
	out["jpeg"] = append([]byte(nil), b.Bytes()...)
	b.Reset()
	pal := image.NewPaletted(src.Rect, []color.Color{color.Transparent, color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}})
	for i := range pal.Pix {
		pal.Pix[i] = uint8(i % 3)
	}
	gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{pal, pal}, Delay: []int{5, 20}, LoopCount: 0})
	out["gif"] = append([]byte(nil), b.Bytes()...)
	return out
}

func TestDecodeImageCodecs(t *testing.T) {
	for name, data := range encodedSamples(t) {
		img, f, err := DecodeImage(bytes.NewReader(data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if f != name {
			t.Errorf("%s: format %q", name, f)
		}
		rgba := img.(*image.RGBA)
		if rgba.Rect.Dx() != 16 || rgba.Rect.Dy() != 8 {
			t.Errorf("%s: size %v", name, rgba.Rect)
		}
		if name == "png" {
			// pixel (4,0): NRGBA{64,0,200,223} → premultiplied
			got := rgba.Pix[rgba.PixOffset(4, 0):][:4]
			want := []uint8{mul255(64, 223), 0, mul255(200, 223), 223}
			for k := range want {
				if d := int(got[k]) - int(want[k]); d < -1 || d > 1 {
					t.Errorf("png premul pixel %v want %v", got, want)
					break
				}
			}
		}
	}
	anim, err := DecodeImageAll(encodedSamples(t)["gif"])
	if err != nil || len(anim.Frames) != 2 {
		t.Fatalf("gif anim: %v", err)
	}
	if anim.Frames[1].DelayMS != 200 {
		t.Errorf("gif delay %d", anim.Frames[1].DelayMS)
	}
}

func FuzzDecodeImageCodecs(f *testing.F) {
	for _, d := range encodedSamples(f) {
		f.Add(d)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		img, _, err := DecodeImageBytes(data)
		if err == nil {
			if _, ok := img.(*image.RGBA); !ok {
				t.Fatal("non-RGBA result")
			}
		}
		DecodeImageAll(data)
	})
}
