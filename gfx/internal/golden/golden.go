// Package golden implements golden-image checks for gfx tests.
//
// References live in gfx/testdata/golden as NAME.rgba.z (zlib-compressed
// raw premultiplied RGBA with a 16-byte header: "GFXG", width, height,
// reserved) which is what tests compare against, plus NAME.png for humans.
// Run `go test ./gfx ./gfx/text -run Golden -update` to (re)generate them; missing references are
// created on first run.
package golden

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

var update = flag.Bool("update", false, "regenerate golden images")

// Dir returns the absolute golden directory (gfx/testdata/golden).
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "golden")
}

// Check compares img with the named reference. Pixels may differ by at
// most tol per channel; up to maxBad pixels may exceed it.
func Check(t testing.TB, name string, img *image.RGBA, tol int, maxBad int) {
	t.Helper()
	dir := Dir()
	ref := filepath.Join(dir, name+".rgba.z")
	if _, err := os.Stat(ref); *update || os.IsNotExist(err) {
		if err := write(dir, name, img); err != nil {
			t.Fatalf("writing golden %s: %v", name, err)
		}
		t.Logf("wrote golden %s", name)
		return
	}
	want, err := read(ref)
	if err != nil {
		t.Fatalf("reading golden %s: %v", name, err)
	}
	if want.Rect.Size() != img.Rect.Size() {
		t.Fatalf("golden %s: size %v, got %v", name, want.Rect.Size(), img.Rect.Size())
	}
	bad, worst := 0, 0
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := img.Pix[img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y):]
			b := want.Pix[want.PixOffset(x, y):]
			d := 0
			for k := 0; k < 4; k++ {
				v := int(a[k]) - int(b[k])
				if v < 0 {
					v = -v
				}
				d = max(d, v)
			}
			worst = max(worst, d)
			if d > tol {
				bad++
			}
		}
	}
	if bad > maxBad {
		out := filepath.Join(os.TempDir(), "golden-"+name+"-got.png")
		writePNG(out, img)
		t.Errorf("golden %s: %d pixels differ by > %d (worst %d); got image written to %s", name, bad, tol, worst, out)
	}
}

func write(dir, name string, img *image.RGBA) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	hdr := make([]byte, 16)
	copy(hdr, "GFXG")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(img.Rect.Dx()))
	binary.LittleEndian.PutUint32(hdr[8:], uint32(img.Rect.Dy()))
	zw.Write(hdr)
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		o := img.PixOffset(img.Rect.Min.X, y)
		zw.Write(img.Pix[o : o+4*img.Rect.Dx()])
	}
	zw.Close()
	if err := os.WriteFile(filepath.Join(dir, name+".rgba.z"), buf.Bytes(), 0o644); err != nil {
		return err
	}
	return writePNG(filepath.Join(dir, name+".png"), img)
}

func writePNG(path string, img *image.RGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func read(path string) (*image.RGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(zr, 64<<20))
	if err != nil {
		return nil, err
	}
	if len(raw) < 16 || string(raw[:4]) != "GFXG" {
		return nil, fmt.Errorf("bad golden header")
	}
	w := int(binary.LittleEndian.Uint32(raw[4:]))
	h := int(binary.LittleEndian.Uint32(raw[8:]))
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 || len(raw)-16 != w*h*4 {
		return nil, fmt.Errorf("bad golden size")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, raw[16:])
	return img, nil
}
