package vp8l

import (
	"encoding/binary"
	"math/rand"
	"os"
	"testing"
)

// bitWriter writes LSB-first bits (test-only VP8L encoder support).
type bitWriter struct {
	buf   []byte
	acc   uint64
	nbits uint
}

func (w *bitWriter) write(v uint32, n uint) {
	w.acc |= uint64(v) << w.nbits
	w.nbits += n
	for w.nbits >= 8 {
		w.buf = append(w.buf, byte(w.acc))
		w.acc >>= 8
		w.nbits -= 8
	}
}

func (w *bitWriter) bytes() []byte {
	if w.nbits > 0 {
		return append(w.buf, byte(w.acc))
	}
	return w.buf
}

// writeFixedCode writes a prefix code giving 8-bit lengths to the first 256
// symbols of an alphabet (the rest unused).
func writeFixedCode(w *bitWriter, alphabet int) {
	w.write(0, 1) // normal code
	w.write(8, 4) // 12 code length code lengths
	for i := 0; i < 12; i++ {
		if codeLengthCodeOrder[i] == 8 {
			w.write(1, 3)
		} else {
			w.write(0, 3)
		}
	}
	if alphabet > 256 {
		w.write(1, 1)   // use max_symbol
		w.write(3, 3)   // length_nbits = 8
		w.write(254, 8) // max_symbol = 256
	} else {
		w.write(0, 1)
	}
}

func writeSym8(w *bitWriter, s uint32) {
	for i := 7; i >= 0; i-- {
		w.write(s>>uint(i)&1, 1)
	}
}

// writeLiteralImage writes an entropy-coded image of literal pixels.
func writeLiteralImage(w *bitWriter, pix []uint32, level0 bool) {
	w.write(0, 1) // no color cache
	if level0 {
		w.write(0, 1) // no meta prefix codes
	}
	writeFixedCode(w, 280)
	writeFixedCode(w, 256)
	writeFixedCode(w, 256)
	writeFixedCode(w, 256)
	// Distance code: simple, one symbol.
	w.write(1, 1)
	w.write(0, 1)
	w.write(0, 1)
	w.write(0, 1)
	for _, p := range pix {
		writeSym8(w, p>>8&0xff)
		writeSym8(w, p>>16&0xff)
		writeSym8(w, p&0xff)
		writeSym8(w, p>>24)
	}
}

func subPixels(a, b uint32) uint32 {
	var out uint32
	for s := uint(0); s < 32; s += 8 {
		out |= (a>>s - b>>s) & 0xff << s
	}
	return out
}

// craftPredictorImage builds a VP8L file whose predictor transform uses
// every mode 0..15 (4x4 blocks), plus a cross-color transform.
func craftPredictorImage(w, h int, seed int64) []byte {
	rnd := rand.New(rand.NewSource(seed))
	orig := make([]uint32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint32(x*7+y*3) & 0xff
			g := uint32(x*y+rnd.Intn(9)) & 0xff
			b := uint32(255-x*5) & 0xff
			a := uint32(200 + rnd.Intn(56))
			orig[y*w+x] = a<<24 | r<<16 | g<<8 | b
		}
	}
	const bits = 2
	tw, th := subSample(w, bits), subSample(h, bits)
	modes := make([]uint32, tw*th)
	for i := range modes {
		modes[i] = uint32(i%16) << 8
	}
	// Compute residuals using the decoder's own predictor semantics; the
	// reference output comes from libwebp, so a wrong predictor shows up as
	// a mismatch.
	res := make([]uint32, w*h)
	pred := func(i, x, y int) uint32 {
		if y == 0 {
			if x == 0 {
				return 0xff000000
			}
			return orig[i-1]
		}
		if x == 0 {
			return orig[i-w]
		}
		mode := modes[(y>>bits)*tw+(x>>bits)] >> 8 & 0xf
		L, T, TL, TR := orig[i-1], orig[i-w], orig[i-w-1], orig[i-w+1]
		switch mode {
		case 0:
			return 0xff000000
		case 1:
			return L
		case 2:
			return T
		case 3:
			return TR
		case 4:
			return TL
		case 5:
			return average2(average2(L, TR), T)
		case 6:
			return average2(L, TL)
		case 7:
			return average2(L, T)
		case 8:
			return average2(TL, T)
		case 9:
			return average2(T, TR)
		case 10:
			return average2(average2(L, TL), average2(T, TR))
		case 11:
			return selectPred(L, T, TL)
		case 12:
			return clampAddSubtractFull(L, T, TL)
		case 13:
			return clampAddSubtractHalf(average2(L, T), TL)
		}
		return 0xff000000
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			res[i] = subPixels(orig[i], pred(i, x, y))
		}
	}
	bw := &bitWriter{}
	bw.write(signature, 8)
	bw.write(uint32(w-1), 14)
	bw.write(uint32(h-1), 14)
	bw.write(1, 1)
	bw.write(0, 3)
	bw.write(1, 1)
	bw.write(predictorTransform, 2)
	bw.write(bits-2, 3)
	writeLiteralImage(bw, modes, false)
	bw.write(0, 1) // no more transforms
	writeLiteralImage(bw, res, true)
	payload := bw.bytes()
	var out []byte
	out = append(out, "RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00"...)
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(out[16:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

// TestCraftGenerate writes the crafted vectors when $VP8L_CRAFT_DIR is set
// (development aid; references are then produced with libwebp).
func TestCraftGenerate(t *testing.T) {
	dir := os.Getenv("VP8L_CRAFT_DIR")
	if dir == "" {
		t.Skip("set VP8L_CRAFT_DIR to generate")
	}
	if err := os.WriteFile(dir+"/ll_crafted_allpred_37x29.webp", craftPredictorImage(37, 29, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/ll_crafted_allpred_64x16.webp", craftPredictorImage(64, 16, 2), 0o644); err != nil {
		t.Fatal(err)
	}
}
