// Package zstd implements a pure-Go decoder for the Zstandard compressed
// data format (RFC 8878): frames, skippable frames, raw/RLE/compressed
// blocks, Huffman-coded literals, FSE-coded sequences with repeat offsets
// and the optional XXH64 content checksum. Dictionaries are not
// supported (a frame naming a dictionary is rejected).
//
// It decodes whole in-memory inputs only. Every input is treated as
// hostile: the decompressed size is capped by the caller, the window size
// is capped (8 MiB by default, the HTTP limit of RFC 9659), all table
// sizes are bounded and malformed input yields an error, never a panic.
package zstd

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	// ErrFormat reports malformed input.
	ErrFormat = errors.New("zstd: invalid data")
	// ErrTruncated reports input that ends inside a frame.
	ErrTruncated = errors.New("zstd: truncated input")
	// ErrTooLarge reports that the output would exceed the size cap.
	ErrTooLarge = errors.New("zstd: decompressed data exceeds size limit")
	// ErrWindowTooLarge reports a frame whose window exceeds the cap.
	ErrWindowTooLarge = errors.New("zstd: window size exceeds limit")
	// ErrDictionary reports a frame that requires a dictionary.
	ErrDictionary = errors.New("zstd: dictionaries are not supported")
	// ErrChecksum reports a content checksum mismatch.
	ErrChecksum = errors.New("zstd: content checksum mismatch")
)

func errCorrupt(msg string) error { return fmt.Errorf("%w: %s", ErrFormat, msg) }

const (
	// DefaultMaxWindow is the default window size cap (8 MiB).
	DefaultMaxWindow = 8 << 20
	maxBlockSize     = 128 << 10
	frameMagic       = 0xFD2FB528
	skippableMask    = 0xFFFFFFF0
	skippableMagic   = 0x184D2A50
	maxPrealloc      = 1 << 20
)

// Options configures DecodeOptions.
type Options struct {
	// MaxOutput caps the total decompressed size (negative means 0).
	MaxOutput int
	// MaxWindow caps the window size a frame may declare (<= 0:
	// DefaultMaxWindow).
	MaxWindow int
}

// Decode decompresses all frames in src, failing if the output would
// exceed maxSize bytes. The window size is capped at DefaultMaxWindow.
func Decode(src []byte, maxSize int) ([]byte, error) {
	return DecodeOptions(src, Options{MaxOutput: maxSize})
}

// DecodeOptions decompresses all frames (and skips skippable frames) in
// src.
func DecodeOptions(src []byte, o Options) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("%w (internal: %v)", ErrFormat, r)
		}
	}()
	d := &decoder{maxOut: max(o.MaxOutput, 0), maxWindow: o.MaxWindow}
	if d.maxWindow <= 0 {
		d.maxWindow = DefaultMaxWindow
	}
	if len(src) == 0 {
		return nil, ErrTruncated
	}
	for len(src) > 0 {
		if len(src) < 4 {
			return nil, ErrTruncated
		}
		magic := binary.LittleEndian.Uint32(src)
		if magic&skippableMask == skippableMagic {
			if len(src) < 8 {
				return nil, ErrTruncated
			}
			size := uint64(binary.LittleEndian.Uint32(src[4:]))
			if size > uint64(len(src)-8) {
				return nil, ErrTruncated
			}
			src = src[8+int(size):]
			continue
		}
		if magic != frameMagic {
			return nil, errCorrupt("bad frame magic")
		}
		n, err := d.frame(src[4:])
		if err != nil {
			return nil, err
		}
		src = src[4+n:]
	}
	if d.out == nil {
		d.out = []byte{}
	}
	return d.out, nil
}

type decoder struct {
	out       []byte
	maxOut    int
	maxWindow int

	// Per-frame state.
	frameStart int
	window     int
	rep        [3]int
	huff       huffTable
	haveHuff   bool
	llT        *fseTable // previous tables for Repeat mode (nil: none)
	ofT        *fseTable
	mlT        *fseTable
	llTab      fseTable
	ofTab      fseTable
	mlTab      fseTable
	llRLE      fseTable
	ofRLE      fseTable
	mlRLE      fseTable
	scratch    fseTable
	litBuf     []byte
}

// emit appends p to the output, enforcing the size cap.
func (d *decoder) emit(p []byte) error {
	if len(p) > d.maxOut-len(d.out) {
		return ErrTooLarge
	}
	d.out = append(d.out, p...)
	return nil
}

// frame decodes one frame (after the magic number) and returns the bytes
// consumed.
func (d *decoder) frame(src []byte) (int, error) {
	if len(src) < 1 {
		return 0, ErrTruncated
	}
	fhd := src[0]
	p := 1
	fcsFlag := fhd >> 6
	single := fhd&0x20 != 0
	if fhd&0x08 != 0 {
		return 0, errCorrupt("reserved frame header bit set")
	}
	hasChecksum := fhd&0x04 != 0
	didFlag := fhd & 3

	var window uint64
	if !single {
		if p >= len(src) {
			return 0, ErrTruncated
		}
		wd := src[p]
		p++
		wlog := 10 + uint(wd>>3)
		base := uint64(1) << wlog
		window = base + (base/8)*uint64(wd&7)
	}
	didSize := [4]int{0, 1, 2, 4}[didFlag]
	if p+didSize > len(src) {
		return 0, ErrTruncated
	}
	var did uint32
	for i := 0; i < didSize; i++ {
		did |= uint32(src[p+i]) << (8 * i)
	}
	p += didSize
	if did != 0 {
		return 0, ErrDictionary
	}
	fcsSize := [4]int{0, 2, 4, 8}[fcsFlag]
	if fcsFlag == 0 && single {
		fcsSize = 1
	}
	if p+fcsSize > len(src) {
		return 0, ErrTruncated
	}
	var fcs uint64
	for i := 0; i < fcsSize; i++ {
		fcs |= uint64(src[p+i]) << (8 * i)
	}
	if fcsSize == 2 {
		fcs += 256
	}
	p += fcsSize
	if single {
		window = fcs
	}
	if window > uint64(d.maxWindow) {
		return 0, ErrWindowTooLarge
	}
	if fcsSize > 0 && fcs > uint64(d.maxOut-len(d.out)) {
		return 0, ErrTooLarge
	}
	if fcsSize > 0 {
		// Reserve modestly: the declared size comes from the input.
		if want := int(min(fcs, maxPrealloc)); cap(d.out)-len(d.out) < want {
			n := make([]byte, len(d.out), len(d.out)+want)
			copy(n, d.out)
			d.out = n
		}
	}

	d.frameStart = len(d.out)
	d.window = int(window)
	d.rep = [3]int{1, 4, 8}
	d.haveHuff = false
	d.llT, d.ofT, d.mlT = nil, nil, nil
	blockMax := min(d.window, maxBlockSize)

	for {
		if p+3 > len(src) {
			return 0, ErrTruncated
		}
		bh := uint32(src[p]) | uint32(src[p+1])<<8 | uint32(src[p+2])<<16
		p += 3
		last := bh&1 != 0
		btype := (bh >> 1) & 3
		bsize := int(bh >> 3)
		if bsize > blockMax {
			return 0, errCorrupt("block larger than maximum block size")
		}
		switch btype {
		case 0: // raw
			if p+bsize > len(src) {
				return 0, ErrTruncated
			}
			if err := d.emit(src[p : p+bsize]); err != nil {
				return 0, err
			}
			p += bsize
		case 1: // RLE
			if p+1 > len(src) {
				return 0, ErrTruncated
			}
			if bsize > d.maxOut-len(d.out) {
				return 0, ErrTooLarge
			}
			b := src[p]
			for i := 0; i < bsize; i++ {
				d.out = append(d.out, b)
			}
			p++
		case 2: // compressed
			if p+bsize > len(src) {
				return 0, ErrTruncated
			}
			if err := d.compressedBlock(src[p : p+bsize]); err != nil {
				return 0, err
			}
			p += bsize
		default:
			return 0, errCorrupt("reserved block type")
		}
		if last {
			break
		}
	}
	content := d.out[d.frameStart:]
	if fcsSize > 0 && uint64(len(content)) != fcs {
		return 0, errCorrupt("frame content size mismatch")
	}
	if hasChecksum {
		if p+4 > len(src) {
			return 0, ErrTruncated
		}
		if binary.LittleEndian.Uint32(src[p:]) != uint32(xxhash64(content)) {
			return 0, ErrChecksum
		}
		p += 4
	}
	return p, nil
}

// compressedBlock decodes one compressed block (RFC 8878 section 3.1.1.3).
func (d *decoder) compressedBlock(b []byte) error {
	lits, n, err := d.literals(b)
	if err != nil {
		return err
	}
	return d.sequences(b[n:], lits)
}

// literals decodes the literals section and returns the literals and the
// section's size.
func (d *decoder) literals(b []byte) ([]byte, int, error) {
	if len(b) < 1 {
		return nil, 0, errCorrupt("missing literals section")
	}
	ltype := b[0] & 3
	sf := (b[0] >> 2) & 3
	if ltype <= 1 {
		var size, hl int
		switch sf {
		case 0, 2:
			size, hl = int(b[0]>>3), 1
		case 1:
			if len(b) < 2 {
				return nil, 0, errCorrupt("truncated literals header")
			}
			size, hl = int(b[0]>>4)+int(b[1])<<4, 2
		case 3:
			if len(b) < 3 {
				return nil, 0, errCorrupt("truncated literals header")
			}
			size, hl = int(b[0]>>4)+int(b[1])<<4+int(b[2])<<12, 3
		}
		if size > maxBlockSize {
			return nil, 0, errCorrupt("literals too large")
		}
		if ltype == 0 {
			if hl+size > len(b) {
				return nil, 0, errCorrupt("truncated raw literals")
			}
			return b[hl : hl+size], hl + size, nil
		}
		if hl+1 > len(b) {
			return nil, 0, errCorrupt("truncated RLE literals")
		}
		buf := d.lits(size)
		for i := range buf {
			buf[i] = b[hl]
		}
		return buf, hl + 1, nil
	}

	var hl, nbits int
	streams := 4
	switch sf {
	case 0:
		hl, nbits, streams = 3, 10, 1
	case 1:
		hl, nbits = 3, 10
	case 2:
		hl, nbits = 4, 14
	case 3:
		hl, nbits = 5, 18
	}
	if len(b) < hl {
		return nil, 0, errCorrupt("truncated literals header")
	}
	var hdr uint64
	for i := 0; i < hl; i++ {
		hdr |= uint64(b[i]) << (8 * i)
	}
	mask := uint64(1)<<nbits - 1
	regen := int((hdr >> 4) & mask)
	comp := int((hdr >> (4 + uint(nbits))) & mask)
	if regen > maxBlockSize {
		return nil, 0, errCorrupt("literals too large")
	}
	if hl+comp > len(b) {
		return nil, 0, errCorrupt("truncated compressed literals")
	}
	data := b[hl : hl+comp]
	if ltype == 2 {
		d.haveHuff = false
		n, err := d.huff.read(data, &d.scratch)
		if err != nil {
			return nil, 0, err
		}
		d.haveHuff = true
		data = data[n:]
	} else if !d.haveHuff {
		return nil, 0, errCorrupt("treeless literals without previous Huffman table")
	}
	out := d.lits(regen)
	if streams == 1 {
		if err := d.huff.decodeStream(out, data); err != nil {
			return nil, 0, err
		}
		return out, hl + comp, nil
	}
	if len(data) < 6 {
		return nil, 0, errCorrupt("truncated jump table")
	}
	s1 := int(binary.LittleEndian.Uint16(data))
	s2 := int(binary.LittleEndian.Uint16(data[2:]))
	s3 := int(binary.LittleEndian.Uint16(data[4:]))
	data = data[6:]
	s4 := len(data) - s1 - s2 - s3
	if s4 < 0 {
		return nil, 0, errCorrupt("bad jump table")
	}
	seg := (regen + 3) / 4
	last := regen - 3*seg
	if last < 0 {
		return nil, 0, errCorrupt("too few literals for four streams")
	}
	sizes := [4]int{s1, s2, s3, s4}
	outs := [4]int{seg, seg, seg, last}
	op, ip := 0, 0
	for i := 0; i < 4; i++ {
		if err := d.huff.decodeStream(out[op:op+outs[i]], data[ip:ip+sizes[i]]); err != nil {
			return nil, 0, err
		}
		op += outs[i]
		ip += sizes[i]
	}
	return out, hl + comp, nil
}

func (d *decoder) lits(n int) []byte {
	if cap(d.litBuf) < n {
		d.litBuf = make([]byte, n, max(n, 4096))
	}
	return d.litBuf[:n]
}

// Sequence code tables (RFC 8878 section 3.1.1.3.2.1.1).
var (
	llBase = [36]uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
		16, 18, 20, 22, 24, 28, 32, 40, 48, 64, 128, 256, 512, 1024, 2048, 4096,
		8192, 16384, 32768, 65536}
	llBits = [36]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		1, 1, 1, 1, 2, 2, 3, 3, 4, 6, 7, 8, 9, 10, 11, 12,
		13, 14, 15, 16}
	mlBase = [53]uint32{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18,
		19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34,
		35, 37, 39, 41, 43, 47, 51, 59, 67, 83, 99, 131, 259, 515, 1027, 2051,
		4099, 8195, 16387, 32771, 65539}
	mlBits = [53]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		1, 1, 1, 1, 2, 2, 3, 3, 4, 4, 5, 7, 8, 9, 10, 11,
		12, 13, 14, 15, 16}
)

const (
	maxLLSymbol = 35
	maxMLSymbol = 52
	maxOFSymbol = 31
	maxLLLog    = 9
	maxMLLog    = 9
	maxOFLog    = 8
)

// setupTable selects the decoding table for one symbol type according to
// its compression mode and returns the bytes of b it consumed.
func (d *decoder) setupTable(mode uint8, cur **fseTable, def, tab, rle *fseTable, maxSym int, maxLog uint, b []byte) (int, error) {
	switch mode {
	case 0:
		*cur = def
		return 0, nil
	case 1:
		if len(b) < 1 {
			return 0, errCorrupt("truncated RLE table")
		}
		if int(b[0]) > maxSym {
			return 0, errCorrupt("RLE symbol out of range")
		}
		rle.buildRLE(b[0])
		*cur = rle
		return 1, nil
	case 2:
		norm, alog, n, err := readNCount(b, maxSym, maxLog)
		if err != nil {
			return 0, err
		}
		if err := tab.build(norm, alog); err != nil {
			*cur = nil
			return 0, err
		}
		*cur = tab
		return n, nil
	default:
		if *cur == nil {
			return 0, errCorrupt("repeat table mode without previous table")
		}
		return 0, nil
	}
}

// sequences decodes the sequences section and executes the sequences.
func (d *decoder) sequences(b []byte, lits []byte) error {
	blockStart := len(d.out)
	if len(b) < 1 {
		return errCorrupt("missing sequences section")
	}
	nseq := int(b[0])
	p := 1
	switch {
	case nseq == 0:
		if len(b) != 1 {
			return errCorrupt("trailing data after empty sequences section")
		}
		return d.emit(lits)
	case nseq < 128:
	case nseq < 255:
		if len(b) < 2 {
			return errCorrupt("truncated sequences header")
		}
		nseq = (nseq-128)<<8 + int(b[1])
		p = 2
	default:
		if len(b) < 3 {
			return errCorrupt("truncated sequences header")
		}
		nseq = int(b[1]) + int(b[2])<<8 + 0x7F00
		p = 3
	}
	if p >= len(b) {
		return errCorrupt("truncated sequences header")
	}
	modes := b[p]
	p++
	if modes&3 != 0 {
		return errCorrupt("reserved symbol compression mode bits set")
	}
	n, err := d.setupTable(modes>>6, &d.llT, &llDefault, &d.llTab, &d.llRLE, maxLLSymbol, maxLLLog, b[p:])
	if err != nil {
		return err
	}
	p += n
	n, err = d.setupTable((modes>>4)&3, &d.ofT, &ofDefault, &d.ofTab, &d.ofRLE, maxOFSymbol, maxOFLog, b[p:])
	if err != nil {
		return err
	}
	p += n
	n, err = d.setupTable((modes>>2)&3, &d.mlT, &mlDefault, &d.mlTab, &d.mlRLE, maxMLSymbol, maxMLLog, b[p:])
	if err != nil {
		return err
	}
	p += n

	var br revBits
	if err := br.init(b[p:]); err != nil {
		return err
	}
	var llS, ofS, mlS fseState
	llS.init(d.llT, &br)
	ofS.init(d.ofT, &br)
	mlS.init(d.mlT, &br)

	litPos := 0
	for i := 0; i < nseq; i++ {
		llCode, mlCode, ofCode := llS.symbol(), mlS.symbol(), ofS.symbol()
		if llCode > maxLLSymbol || mlCode > maxMLSymbol || ofCode > maxOFSymbol {
			return errCorrupt("sequence code out of range")
		}
		ofv := uint64(1)<<ofCode + br.read(uint(ofCode))
		ml := int(mlBase[mlCode]) + int(br.read(uint(mlBits[mlCode])))
		ll := int(llBase[llCode]) + int(br.read(uint(llBits[llCode])))
		if br.overflow() {
			return errCorrupt("sequence bit stream overrun")
		}

		var off int
		if ofv > 3 {
			off = int(ofv - 3)
			d.rep[2], d.rep[1], d.rep[0] = d.rep[1], d.rep[0], off
		} else {
			idx := int(ofv) - 1
			if ll == 0 {
				idx++
			}
			switch idx {
			case 0:
				off = d.rep[0]
			case 1:
				off = d.rep[1]
				d.rep[1], d.rep[0] = d.rep[0], off
			case 2:
				off = d.rep[2]
				d.rep[2], d.rep[1], d.rep[0] = d.rep[1], d.rep[0], off
			default:
				off = d.rep[0] - 1
				if off <= 0 {
					return errCorrupt("zero repeat offset")
				}
				d.rep[2], d.rep[1], d.rep[0] = d.rep[1], d.rep[0], off
			}
		}

		if i != nseq-1 {
			llS.update(&br)
			mlS.update(&br)
			ofS.update(&br)
		}

		// Execute: literals, then the match.
		if ll > len(lits)-litPos {
			return errCorrupt("sequence uses more literals than available")
		}
		if err := d.emit(lits[litPos : litPos+ll]); err != nil {
			return err
		}
		litPos += ll
		if off > len(d.out)-d.frameStart || off > d.window {
			return errCorrupt("match offset beyond window")
		}
		if ml > d.maxOut-len(d.out) {
			return ErrTooLarge
		}
		if len(d.out)+ml-blockStart > maxBlockSize {
			return errCorrupt("block decompresses beyond maximum block size")
		}
		start := len(d.out) - off
		if off >= ml {
			d.out = append(d.out, d.out[start:start+ml]...)
		} else {
			for k := 0; k < ml; k++ {
				d.out = append(d.out, d.out[start+k])
			}
		}
	}
	if !br.finished() {
		return errCorrupt("sequence bit stream not fully consumed")
	}
	if err := d.emit(lits[litPos:]); err != nil {
		return err
	}
	if len(d.out)-blockStart > maxBlockSize {
		return errCorrupt("block decompresses beyond maximum block size")
	}
	return nil
}
