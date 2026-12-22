package inflate

import (
	"bytes"
	"compress/flate"
	"io"
	"testing"
	"time"
)

// lsbWriter packs bits LSB-first, as DEFLATE does.
type lsbWriter struct {
	out []byte
	acc uint64
	n   uint
}

func (w *lsbWriter) bits(v uint64, n uint) {
	w.acc |= v << w.n
	w.n += n
	for w.n >= 8 {
		w.out = append(w.out, byte(w.acc))
		w.acc >>= 8
		w.n -= 8
	}
}

// code writes a Huffman code (given MSB-first, as in the RFC).
func (w *lsbWriter) code(c uint64, n uint) {
	for i := int(n) - 1; i >= 0; i-- {
		w.bits(c>>uint(i)&1, 1)
	}
}

func (w *lsbWriter) flush() []byte {
	if w.n > 0 {
		w.out = append(w.out, byte(w.acc))
		w.acc, w.n = 0, 0
	}
	return w.out
}

// emptyDynamicBlocks returns a valid raw DEFLATE stream made of n dynamic
// Huffman blocks that each contain only the end-of-block symbol (92 bits
// per block, no output), followed by an empty final fixed block.
func emptyDynamicBlocks(n int) []byte {
	w := &lsbWriter{}
	for i := 0; i < n; i++ {
		w.bits(0, 1)  // BFINAL
		w.bits(2, 2)  // BTYPE = dynamic
		w.bits(0, 5)  // HLIT = 257
		w.bits(0, 5)  // HDIST = 1
		w.bits(14, 4) // HCLEN = 18: lengths in clenOrd order up to symbol 1
		for _, sym := range clenOrd[:18] {
			switch sym {
			case 18:
				w.bits(1, 3) // code "0"
			case 0, 1:
				w.bits(2, 3) // codes "10" and "11"
			default:
				w.bits(0, 3)
			}
		}
		// 256 zero lengths: 18(138) + 18(118).
		w.code(0, 1)
		w.bits(138-11, 7)
		w.code(0, 1)
		w.bits(118-11, 7)
		w.code(3, 2) // symbol 256: length 1
		w.code(2, 2) // the single distance code: length 0
		w.code(0, 1) // end of block (the only code, "0")
	}
	w.bits(1, 1) // BFINAL
	w.bits(1, 2) // fixed
	w.code(0, 7) // end of block
	return w.flush()
}

// TestReviewEmptyBlocks: streams made only of empty blocks (stored blocks
// of length 0, or dynamic blocks holding just an end-of-block code) produce
// no output but must still terminate in time linear in the input, and
// agree with compress/flate.
func TestReviewEmptyBlocks(t *testing.T) {
	// Stored blocks of length 0: 5 bytes each.
	var stored []byte
	for i := 0; i < 200000; i++ {
		stored = append(stored, 0x00, 0x00, 0x00, 0xff, 0xff)
	}
	stored = append(stored, 0x01, 0x00, 0x00, 0xff, 0xff)
	st := time.Now()
	out, n, err := Inflate(stored, 1<<20)
	t.Logf("empty stored blocks: %d bytes in %v", len(stored), time.Since(st))
	if err != nil || len(out) != 0 || n != len(stored) {
		t.Fatalf("stored: out=%d n=%d err=%v", len(out), n, err)
	}
	// The same, cut at every offset of the first few blocks, is truncated,
	// never a hang or a panic.
	for cut := 0; cut < 32; cut++ {
		if _, _, err := Inflate(stored[:cut], 1<<20); err != ErrTruncated {
			t.Fatalf("cut %d: %v", cut, err)
		}
	}

	dyn := emptyDynamicBlocks(100000)
	ref, rerr := io.ReadAll(flate.NewReader(bytes.NewReader(dyn)))
	if rerr != nil || len(ref) != 0 {
		t.Fatalf("crafted stream is not valid DEFLATE per compress/flate: %v", rerr)
	}
	st = time.Now()
	out, n, err = Inflate(dyn, 1<<20)
	el := time.Since(st)
	t.Logf("empty dynamic blocks: %d bytes in %v (%.0f ns/input byte)", len(dyn), el, float64(el.Nanoseconds())/float64(len(dyn)))
	if err != nil || len(out) != 0 || n != len(dyn) {
		t.Fatalf("dynamic: out=%d n=%d err=%v", len(out), n, err)
	}
}

// TestReviewTableBounds drives the Huffman table builder with every
// two-length combination at the extremes (lengths straddling the 9-bit
// primary table) and decodes zeros/ones through it; malformed tables must
// be rejected or decode to errors, never index out of range.
func TestReviewTableBounds(t *testing.T) {
	for l1 := uint8(0); l1 <= maxCodeBits+1; l1++ {
		for l2 := uint8(0); l2 <= maxCodeBits+1; l2++ {
			for _, n := range []int{1, 2, 19, 30, 286, 288} {
				lens := make([]uint8, n)
				for i := range lens {
					if i%2 == 0 {
						lens[i] = l1
					} else {
						lens[i] = l2
					}
				}
				var h huffTable
				if err := h.build(lens); err != nil {
					continue
				}
				for _, fillByte := range []byte{0x00, 0xff, 0xaa, 0x55} {
					br := bitReader{src: bytes.Repeat([]byte{fillByte}, 64)}
					for k := 0; k < 30; k++ {
						if sym, ok := br.decode(&h); ok && (sym < 0 || sym >= n) {
							t.Fatalf("l1=%d l2=%d n=%d: symbol %d out of range", l1, l2, n, sym)
						}
					}
				}
			}
		}
	}
}
