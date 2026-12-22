package jpeg

import (
	"bytes"
	"errors"
	"image"
	"os"
	"testing"
	"time"

	"browser/imagecodec/internal/common"
)

// Security review regression tests (crafted inputs).

func reviewQuant() []byte {
	q := make([]byte, 65)
	for i := 1; i < 65; i++ {
		q[i] = 1
	}
	return seg(0xDB, q...)
}

func reviewSOF(m byte, w, h, ncomp int) []byte {
	sof := []byte{8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), byte(ncomp)}
	for i := 0; i < ncomp; i++ {
		sof = append(sof, byte(i+1), 0x11, 0)
	}
	return seg(m, sof...)
}

func reviewSOS(ncomp int, ss, se, ahal byte) []byte {
	p := []byte{byte(ncomp)}
	for i := 0; i < ncomp; i++ {
		p = append(p, byte(i+1), 0x00)
	}
	return seg(0xDA, append(p, ss, se, ahal)...)
}

// one1BitCode is a DHT payload defining a single 1-bit code "0" for sym.
func one1BitCode(tcth, sym byte) []byte {
	return seg(0xC4, tcth, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, sym)
}

// dcRefineBomb builds a progressive JPEG with ncomp full-resolution
// components whose entropy-coded segments are all empty: one DC first scan
// followed by `scans` DC refinement scans, 8+2*ncomp bytes each. A marker
// directly after an SOS header makes the bit reader supply zero bits, which
// are a valid encoding of "DC diff 0" / "refinement bit 0" for every block.
func dcRefineBomb(w, h, ncomp, scans int) []byte {
	out := []byte{0xFF, 0xD8}
	out = append(out, reviewQuant()...)
	out = append(out, reviewSOF(0xC2, w, h, ncomp)...)
	out = append(out, one1BitCode(0x00, 0x00)...)
	out = append(out, reviewSOS(ncomp, 0, 0, 0x01)...) // DC first, al=1
	for s := 0; s < scans; s++ {
		out = append(out, reviewSOS(ncomp, 0, 0, 0x10)...) // DC refinement
	}
	return append(out, 0xFF, 0xD9)
}

// baselineBomb builds a sequential JPEG with ncomp full-resolution
// components and `scans` SOS segments that each list every component and
// are followed by `after` instead of entropy-coded data. acSym is the
// symbol of the single 1-bit AC code that zero padding decodes to; ri is
// the restart interval (0 for none).
func baselineBomb(w, h, ncomp, scans int, acSym byte, ri int, after []byte) []byte {
	out := []byte{0xFF, 0xD8}
	out = append(out, reviewQuant()...)
	out = append(out, reviewSOF(0xC0, w, h, ncomp)...)
	out = append(out, one1BitCode(0x00, 0x00)...)
	out = append(out, one1BitCode(0x10, acSym)...)
	if ri > 0 {
		out = append(out, seg(0xDD, byte(ri>>8), byte(ri))...)
	}
	for s := 0; s < scans; s++ {
		out = append(out, reviewSOS(ncomp, 0, 63, 0)...)
		out = append(out, after...)
	}
	return append(out, 0xFF, 0xD9)
}

// TestReviewEmptyScansDoNotWalkImage: a scan whose entropy-coded data is
// cut short by a marker must not be "decoded" from the bit reader's zero
// padding for the rest of the image.
//
// Before the fix every SOS header followed by another marker cost a walk
// over every block: at the default limits (8000x8000, 3 components) a
// 416-byte sequential file ran for 50 s until the 16-pass work budget
// tripped, and a 14 KiB progressive file made of 1000 DC refinement scans
// ran for 37 s without any error (DC blocks were charged 1/64 of a block,
// so the budget never tripped).
func TestReviewEmptyScansDoNotWalkImage(t *testing.T) {
	const w, h = 2048, 2048
	rstAhead := []byte{}
	for i := 0; i < 64; i++ {
		// Restart markers numbered one ahead of the expected one make the
		// decoder treat the interval as lost; they must not buy a decode
		// of the interval from padding either.
		rstAhead = append(rstAhead, 0xFF, byte(0xD0+(2*i+1)&7))
	}
	cases := []struct {
		name string
		data []byte
	}{
		{"sequential", baselineBomb(w, h, 3, 20, 0x01, 0, nil)},
		{"sequential-ri1", baselineBomb(w, h, 3, 20, 0x01, 1, nil)},
		{"sequential-ri-max", baselineBomb(w, h, 3, 20, 0x01, 0xFFFF, nil)},
		{"sequential-rst-ahead", baselineBomb(w, h, 3, 20, 0x01, 1024, rstAhead)},
		{"progressive-dc-refine", dcRefineBomb(w, h, 3, 990)},
	}
	for _, c := range cases {
		d := newDecoder(c.data, common.Options{})
		st := time.Now()
		err := d.run(false)
		el := time.Since(st)
		if err != nil || !d.allocated {
			t.Errorf("%s: err %v, allocated %v", c.name, err, d.allocated)
			continue
		}
		blocks := int64(3 * (w / 8) * (h / 8))
		t.Logf("%s: %d input bytes, %d scans, %d block visits (one pass = %d), %v",
			c.name, len(c.data), d.scans, d.visits, 64*blocks, el)
		// Each scan (or each restart marker actually present) may complete
		// at most the one MCU in which the data ran out.
		markers := int64(d.scans) * int64(1+bytes.Count(c.data, []byte{0xFF, 0xD1}))
		if max := markers * 3 * 64 * 4; d.visits > max {
			t.Errorf("%s: %d coefficient visits for %d bytes of input, want <= %d", c.name, d.visits, len(c.data), max)
		}
		if img := d.finish(); img == nil || img.Bounds() != image.Rect(0, 0, w, h) {
			t.Errorf("%s: bad image", c.name)
		}
	}
}

// narrowBandBomb builds a gray progressive JPEG with one DC scan followed
// by `scans` AC scans over the single coefficient 1, each covering the
// whole image with EOB runs (4 bytes per 32767 blocks). The data is all
// real, so this is bounded only by the work budget.
func narrowBandBomb(w, h, scans int) []byte {
	out := []byte{0xFF, 0xD8}
	out = append(out, reviewQuant()...)
	out = append(out, reviewSOF(0xC2, w, h, 1)...)
	out = append(out, one1BitCode(0x00, 0x00)...)
	out = append(out, one1BitCode(0x10, 0xE0)...) // EOB run of 2^14 + 14 bits
	blocks := ((w + 7) / 8) * ((h + 7) / 8)
	out = append(out, reviewSOS(1, 0, 0, 0x00)...)
	bw := &bitWriter{}
	for i := 0; i < blocks; i++ {
		bw.put(0, 1)
	}
	out = append(out, bw.flush()...)
	for s := 0; s < scans; s++ {
		out = append(out, reviewSOS(1, 1, 1, 0x00)...)
		bw := &bitWriter{}
		for left := blocks; left > 0; left -= 32767 {
			bw.put(0, 1)
			bw.put(0x3FFF, 14)
		}
		out = append(out, bw.flush()...)
	}
	return append(out, 0xFF, 0xD9)
}

// TestReviewNarrowBandScanBudget: the work budget charged a block of a
// scan over k coefficients k visits, i.e. 1/64 of a block for DC or
// one-coefficient AC scans, although the per-block overhead dominates
// there. ~1000 such scans (the scan limit) each walked the whole image
// within the "16 pass" budget: 12 s for 130 KiB at the default limits.
// Blocks are now charged at least minBlockVisits.
func TestReviewNarrowBandScanBudget(t *testing.T) {
	data := narrowBandBomb(512, 512, 990)
	st := time.Now()
	img, err := Decode(data, common.Options{}.Norm())
	t.Logf("%d input bytes: %v, err %v", len(data), time.Since(st), err)
	if img == nil || !errors.Is(err, common.ErrLimit) {
		t.Fatalf("want partial image + ErrLimit, got img=%v err=%v", img != nil, err)
	}
	// A plausible number of narrow scans stays within the budget.
	if _, err := Decode(narrowBandBomb(512, 512, 20), common.Options{}.Norm()); err != nil {
		t.Fatalf("20 narrow scans: %v", err)
	}
	// So does a legal spectral-selection script with one scan per
	// coefficient (64 scans per component).
	if got, want := int64(64*minBlockVisits), int64(visitFactor*64); got > want {
		t.Fatalf("one scan per coefficient costs %d visits per block, budget %d", got, want)
	}
}

// sequentialRescan builds a sequential JPEG whose `scans` scans each hold
// real entropy-coded data for every block of the listed components ("DC
// diff 0, end of block": two zero bits per block). With perComp, each scan
// codes one component (a legal non-interleaved file when scans == ncomp);
// otherwise every scan codes all components again.
func sequentialRescan(w, h, ncomp, scans int, perComp bool) []byte {
	out := []byte{0xFF, 0xD8}
	out = append(out, reviewQuant()...)
	out = append(out, reviewSOF(0xC0, w, h, ncomp)...)
	out = append(out, one1BitCode(0x00, 0x00)...)
	out = append(out, one1BitCode(0x10, 0x00)...)
	blocks := ((w + 7) / 8) * ((h + 7) / 8)
	for s := 0; s < scans; s++ {
		n := blocks
		if perComp {
			out = append(out, seg(0xDA, 1, byte(s%ncomp+1), 0x00, 0, 63, 0)...)
		} else {
			out = append(out, reviewSOS(ncomp, 0, 63, 0)...)
			n *= ncomp
		}
		out = append(out, make([]byte, (2*n+7)/8)...)
	}
	return append(out, 0xFF, 0xD9)
}

// TestReviewSequentialRescanBudget: a sequential file codes each
// component in exactly one scan, but the work budget granted it the same
// 16 full passes as a progressive file, and a sequential block is the most
// expensive kind. Rescanning the image is now limited to seqVisitFactor
// passes.
func TestReviewSequentialRescanBudget(t *testing.T) {
	data := sequentialRescan(2048, 2048, 3, 5, false)
	st := time.Now()
	img, err := Decode(data, common.Options{}.Norm())
	t.Logf("5 full scans, %d input bytes: %v, err %v", len(data), time.Since(st), err)
	if img == nil || !errors.Is(err, common.ErrLimit) {
		t.Fatalf("want partial image + ErrLimit, got img=%v err=%v", img != nil, err)
	}
	// Legitimate layouts: one interleaved scan, or one scan per component.
	for _, d := range [][]byte{sequentialRescan(2048, 2048, 3, 1, false), sequentialRescan(2048, 2048, 3, 3, true)} {
		img, err := Decode(d, common.Options{}.Norm())
		if img == nil || err != nil {
			t.Fatalf("legitimate sequential file: %v", err)
		}
		if r, g, b, _ := img.At(2047, 2047).RGBA(); r>>8 != 128 || g>>8 != 128 || b>>8 != 128 {
			t.Fatalf("last pixel %d,%d,%d, want mid gray", r>>8, g>>8, b>>8)
		}
	}
}

// TestReviewDataEndsAtMarker: when a sequential scan is cut short by a
// marker, the rows decoded so far are kept exactly and the remainder is
// left untouched (uniform gray) rather than filled with blocks decoded
// from padding bits.
func TestReviewDataEndsAtMarker(t *testing.T) {
	data := encodeStd(t, synth(96, 96, true), 85)
	full, err := Decode(data, opts())
	if err != nil {
		t.Fatal(err)
	}
	sos := bytes.Index(data, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("no SOS")
	}
	// Keep half of the entropy-coded data, then EOI.
	hdr := sos + 2 + int(data[sos+2])<<8 + int(data[sos+3])
	cut := hdr + (len(data)-2-hdr)/2
	for data[cut-1] == 0xFF { // do not split a stuffed byte
		cut++
	}
	part := append(append([]byte(nil), data[:cut]...), 0xFF, 0xD9)
	img, err := Decode(part, opts())
	if img == nil {
		t.Fatalf("no image: %v", err)
	}
	g, ok := img.(*image.Gray)
	fg, ok2 := full.(*image.Gray)
	if !ok || !ok2 || g.Rect != fg.Rect {
		t.Fatalf("unexpected images %T %T", img, full)
	}
	if !bytes.Equal(g.Pix[:8*g.Stride], fg.Pix[:8*fg.Stride]) {
		t.Error("first block row differs from the full decode")
	}
	for y := 88; y < 96; y++ {
		for x := 0; x < 96; x++ {
			if v := g.Pix[y*g.Stride+x]; v != 128 {
				t.Fatalf("pixel (%d,%d) = %d: undecoded area is not uniform gray", x, y, v)
			}
		}
	}
}

// TestReviewMeasure is a manual timing probe at the default limits
// (REVIEW_SLOW=1); it allocates several hundred MiB.
func TestReviewMeasure(t *testing.T) {
	if os.Getenv("REVIEW_SLOW") == "" {
		t.Skip("set REVIEW_SLOW=1")
	}
	run := func(name string, data []byte) {
		st := time.Now()
		_, err := Decode(data, common.Options{}.Norm())
		t.Logf("%s: %d input bytes: %v, err %v", name, len(data), time.Since(st), err)
	}
	run("dc-refine gray x999", dcRefineBomb(8000, 8000, 1, 999))
	run("dc-refine 3 comps x999", dcRefineBomb(8000, 8000, 3, 999))
	run("sequential 3 comps x20", baselineBomb(8000, 8000, 3, 20, 0x01, 0, nil))
	run("sequential 3 comps x20 ri=1", baselineBomb(8000, 8000, 3, 20, 0x01, 1, nil))
	run("sequential 3 comps x20, real data", sequentialRescan(8000, 8000, 3, 20, false))
	run("narrow band gray x990", narrowBandBomb(8000, 8000, 990))
	run("AC refine EOB runs gray x990", pathologicalProgressive(8000, 8000, 990))
}
