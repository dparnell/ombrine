package jpeg

import "browser/imagecodec/internal/common"

const lutBits = 9

// huffTable is a decoding table for one canonical Huffman code.
type huffTable struct {
	// lut maps the next lutBits bits to (codeLength<<8 | value); a zero
	// entry means the code is longer than lutBits.
	lut     [1 << lutBits]uint16
	maxcode [17]int32 // largest code of each length, -1 if none
	mincode [17]int32 // smallest code of each length
	valptr  [17]int32 // index into vals of the first code of each length
	vals    [256]uint8
	defined bool
}

// build constructs the table from the DHT counts (per length 1..16) and
// symbol values. It rejects oversubscribed code spaces.
func (t *huffTable) build(counts [16]int, vals []byte, isDC bool) error {
	total := 0
	for _, c := range counts {
		total += c
	}
	if total > 256 || total != len(vals) {
		return common.Errorf(common.ErrFormat, "jpeg: bad Huffman table size")
	}
	*t = huffTable{}
	copy(t.vals[:], vals)
	if isDC {
		for _, v := range vals {
			if v > 15 {
				return common.Errorf(common.ErrFormat, "jpeg: bad DC Huffman symbol %d", v)
			}
		}
	}
	code := int32(0)
	k := int32(0)
	for l := 1; l <= 16; l++ {
		n := int32(counts[l-1])
		if n == 0 {
			t.maxcode[l] = -1
		} else {
			t.valptr[l] = k
			t.mincode[l] = code
			// All codes of this length must fit in l bits. (The spec
			// reserves the all-ones code; we tolerate it like many
			// decoders since it is harmless.)
			if code+n > int32(1)<<uint(l) {
				return common.Errorf(common.ErrFormat, "jpeg: oversubscribed Huffman table")
			}
			for i := int32(0); i < n; i++ {
				if l <= lutBits {
					// Fill every LUT entry whose top l bits equal code.
					shift := uint(lutBits - l)
					base := (code + i) << shift
					e := uint16(l)<<8 | uint16(t.vals[k+i])
					for j := int32(0); j < 1<<shift; j++ {
						idx := base + j
						if idx >= 0 && idx < 1<<lutBits {
							t.lut[idx] = e
						}
					}
				}
			}
			code += n
			k += n
			t.maxcode[l] = code - 1
		}
		code <<= 1
	}
	t.defined = true
	return nil
}

// bitReader reads entropy-coded bits, removing 0xFF00 byte stuffing. When
// it reaches a marker or the end of the data, it supplies zero bits (as
// libjpeg does) and records why.
type bitReader struct {
	data    []byte
	pos     int
	acc     uint64
	n       uint // valid bits in acc (right-aligned)
	pad     uint // how many of the low bits of acc are synthetic zero padding
	marker  bool // stopped at a marker; pos points at its 0xFF
	eof     bool // ran out of input
	overrun bool // consumed synthetic padding bits
}

func (br *bitReader) reset(data []byte, pos int) {
	*br = bitReader{data: data, pos: pos}
}

func (br *bitReader) fill() {
	for br.n <= 56 {
		if br.marker || br.eof {
			br.acc <<= 8
			br.n += 8
			br.pad += 8
			continue
		}
		if br.pos >= len(br.data) {
			br.eof = true
			continue
		}
		b := br.data[br.pos]
		if b == 0xFF {
			if br.pos+1 >= len(br.data) {
				br.eof = true
				continue
			}
			if br.data[br.pos+1] != 0x00 {
				br.marker = true
				continue
			}
			br.pos += 2
		} else {
			br.pos++
		}
		br.acc = br.acc<<8 | uint64(b)
		br.n += 8
	}
}

func (br *bitReader) consume(l uint) {
	if l > br.n {
		l = br.n
	}
	br.n -= l
	if br.n < br.pad {
		br.pad = br.n
		br.overrun = true
	}
}

// bits returns the next l (0..16) bits.
func (br *bitReader) bits(l uint) int32 {
	if l == 0 {
		return 0
	}
	if br.n < 16 {
		br.fill()
	}
	v := int32((br.acc >> (br.n - l)) & (1<<l - 1))
	br.consume(l)
	return v
}

func (br *bitReader) bit() bool {
	if br.n < 1 {
		br.fill()
	}
	v := (br.acc>>(br.n-1))&1 != 0
	br.consume(1)
	return v
}

// receiveExtend reads s bits and sign-extends per JPEG F.2.2.1.
func (br *bitReader) receiveExtend(s uint) int32 {
	if s == 0 {
		return 0
	}
	if s > 16 {
		s = 16
	}
	v := br.bits(s)
	if v < int32(1)<<(s-1) {
		v += (int32(-1) << s) + 1
	}
	return v
}

// decode reads one Huffman-coded symbol. Invalid codes yield 0.
func (br *bitReader) decode(t *huffTable) int {
	if br.n < 16 {
		br.fill()
	}
	peek := (br.acc >> (br.n - lutBits)) & (1<<lutBits - 1)
	if e := t.lut[peek]; e != 0 {
		br.consume(uint(e >> 8))
		return int(e & 0xff)
	}
	for l := uint(lutBits + 1); l <= 16; l++ {
		code := int32((br.acc >> (br.n - l)) & (1<<l - 1))
		if code <= t.maxcode[l] {
			br.consume(l)
			return int(t.vals[(t.valptr[l]+code-t.mincode[l])&0xff])
		}
	}
	// Corrupt data: skip the bits like libjpeg and return 0.
	br.consume(16)
	return 0
}
