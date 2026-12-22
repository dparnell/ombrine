package gfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"testing"

	"browser/internal/geom"
)

// fakeCodec is a hostile stand-in for the real image codecs: the "format"
// is 'F','K', u32 width, u32 height, then a mode byte that makes the
// decoder panic, return an oversized image, or succeed.
func fakeConfig(r io.Reader) (image.Config, string, error) {
	var hdr [11]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || hdr[0] != 'F' || hdr[1] != 'K' {
		return image.Config{}, "", errors.New("not fake")
	}
	return image.Config{Width: int(int32(binary.LittleEndian.Uint32(hdr[2:]))), Height: int(int32(binary.LittleEndian.Uint32(hdr[6:]))),
		ColorModel: color.NRGBAModel}, "fake", nil
}

func fakeDecode(r io.Reader) (image.Image, string, error) {
	var hdr [11]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || hdr[0] != 'F' || hdr[1] != 'K' {
		return nil, "", errors.New("not fake")
	}
	w := int(int32(binary.LittleEndian.Uint32(hdr[2:])))
	h := int(int32(binary.LittleEndian.Uint32(hdr[6:])))
	switch hdr[10] % 3 {
	case 0:
		panic("decoder bug")
	case 1:
		// lie: allocate something bigger than the config claimed (bounded for the test)
		return image.NewNRGBA(image.Rect(0, 0, 1<<15+1, 1)), "fake", nil
	}
	if w < 0 || h < 0 || int64(w)*int64(h) > 1<<20 {
		return nil, "", errors.New("test decoder refuses")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	return img, "fake", nil
}

func withFakeCodec(t testing.TB) {
	od, oc := Decoder, ConfigDecoder
	Decoder, ConfigDecoder = fakeDecode, fakeConfig
	t.Cleanup(func() { Decoder, ConfigDecoder = od, oc })
}

func fakeImage(w, h int32, mode byte) []byte {
	b := []byte{'F', 'K', 0, 0, 0, 0, 0, 0, 0, 0, mode}
	binary.LittleEndian.PutUint32(b[2:], uint32(w))
	binary.LittleEndian.PutUint32(b[6:], uint32(h))
	return b
}

func TestDecodeImageWrapper(t *testing.T) {
	od := Decoder
	Decoder = nil
	if _, _, err := DecodeImage(bytes.NewReader([]byte("\x89PNG\r\n\x1a\n...."))); !errors.Is(err, ErrNoDecoder) {
		t.Errorf("no decoder: %v", err)
	}
	Decoder = od
	if _, f, err := DecodeImage(bytes.NewReader([]byte("\xef\xbb\xbf  <?xml version='1.0'?>\n<svg xmlns='http://www.w3.org/2000/svg'/>"))); !errors.Is(err, ErrSVGImage) || f != "svg" {
		t.Errorf("svg: %v %q", err, f)
	}
	withFakeCodec(t)
	// decompression bomb: rejected from the config, before decoding
	if _, _, err := DecodeImage(bytes.NewReader(fakeImage(100000, 100000, 2))); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("bomb: %v", err)
	}
	// decoder panic → error
	if _, _, err := DecodeImage(bytes.NewReader(fakeImage(4, 4, 0))); err == nil {
		t.Errorf("panic not converted")
	}
	// decoder lies about size → rejected after decode
	if _, _, err := DecodeImage(bytes.NewReader(fakeImage(4, 4, 1))); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("liar: %v", err)
	}
	// success: converted to premultiplied RGBA
	img, f, err := DecodeImage(bytes.NewReader(fakeImage(3, 2, 2)))
	if err != nil || f != "fake" {
		t.Fatalf("decode: %v", err)
	}
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba.Rect.Dx() != 3 {
		t.Fatalf("not RGBA")
	}
	for i := 0; i < len(rgba.Pix); i += 4 {
		if rgba.Pix[i] > rgba.Pix[i+3] || rgba.Pix[i+1] > rgba.Pix[i+3] || rgba.Pix[i+2] > rgba.Pix[i+3] {
			t.Fatalf("not premultiplied at %d", i)
		}
	}
	// byte limit
	old := MaxImageBytes
	MaxImageBytes = 10
	if _, _, err := DecodeImage(bytes.NewReader(make([]byte, 11))); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("byte limit: %v", err)
	}
	MaxImageBytes = old
}

func FuzzDecodeImage(f *testing.F) {
	f.Add(fakeImage(4, 4, 2))
	f.Add(fakeImage(4, 4, 0))
	f.Add(fakeImage(-1, 5, 2))
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte("GIF89a"))
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "))
	f.Add([]byte("<svg"))
	f.Add([]byte{0, 0, 1, 0, 1, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		withFakeCodec(t)
		SniffImage(data)
		img, _, err := DecodeImageBytes(data)
		if err == nil {
			if _, ok := img.(*image.RGBA); !ok {
				t.Fatal("non-RGBA result")
			}
		}
		DecodeImageAll(data)
	})
}

// pathFromBytes builds a path from fuzz data (commands + coordinates,
// including huge and NaN values).
func pathFromBytes(data []byte) *Path {
	p := &Path{}
	f := func(i int) float64 {
		if i+2 > len(data) {
			return 0
		}
		v := int16(binary.LittleEndian.Uint16(data[i:]))
		switch v {
		case 32767:
			return math.NaN()
		case -32768:
			return 1e300
		case 32766:
			return math.Inf(-1)
		}
		return float64(v) / 64
	}
	for i := 0; i+1 < len(data) && i < 4096; {
		op := data[i] % 9
		i++
		switch op {
		case 0:
			p.MoveTo(f(i), f(i+2))
			i += 4
		case 1:
			p.LineTo(f(i), f(i+2))
			i += 4
		case 2:
			p.QuadTo(f(i), f(i+2), f(i+4), f(i+6))
			i += 8
		case 3:
			p.CubicTo(f(i), f(i+2), f(i+4), f(i+6), f(i+8), f(i+10))
			i += 12
		case 4:
			p.Close()
		case 5:
			p.ArcToSVG(f(i), f(i+2), f(i+4)*64, data[i%len(data)]&1 == 1, data[i%len(data)]&2 == 2, f(i+6), f(i+8))
			i += 10
		case 6:
			p.Arc(f(i), f(i+2), math.Abs(f(i+4)), f(i+6), f(i+8), data[i%len(data)]&1 == 1)
			i += 10
		case 7:
			p.ArcTo(f(i), f(i+2), f(i+4), f(i+6), math.Abs(f(i+8)))
			i += 10
		case 8:
			p.RoundRect(f(i), f(i+2), f(i+4), f(i+6), UniformRadii(f(i+8)))
			i += 10
		}
	}
	return p
}

func FuzzRasterize(f *testing.F) {
	f.Add([]byte{0, 0, 1, 0, 1, 1, 0, 2, 3, 3, 3, 3, 3, 3, 3, 3, 4}, uint8(0))
	f.Add([]byte{0, 255, 127, 255, 127, 1, 0, 128, 0, 128, 5, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, uint8(3))
	f.Add([]byte{8, 10, 0, 10, 0, 0, 2, 0, 2, 0, 1}, uint8(7))
	f.Fuzz(func(t *testing.T, data []byte, mode uint8) {
		p := pathFromBytes(data)
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		c := NewCanvas(img)
		c.SetTransform(geom.Matrix{A: 1 + float64(mode%3), B: float64(mode%5) * 0.1, C: 0, D: 1, E: 3, F: 4})
		c.Fill(p, FillRule(mode&1), color.NRGBA{255, 0, 0, 200})
		dash := []float64(nil)
		if mode&8 != 0 {
			dash = []float64{float64(mode%7) * 0.5, 1}
		}
		c.Stroke(p, StrokeStyle{Width: float64(mode%5) + 0.5, Cap: LineCap(mode % 3), Join: LineJoin(mode % 4), Dash: dash}, color.NRGBA{0, 0, 255, 255})
		c.ClipPath(p, EvenOdd)
		c.SetCompositeOp(CompositeOp(int(mode) % int(numOps)))
		c.FillRect(geom.RectXYWH(0, 0, 32, 32), color.NRGBA{0, 255, 0, 128})
		p.Contains(geom.Pt(5, 5), NonZero)
		p.Bounds()
	})
}
