// Package inflate is a from-scratch DEFLATE (RFC 1951) and zlib (RFC 1950)
// decompressor designed for hostile input:
//
//   - the output is capped at a caller-supplied maximum (PNG and WebP alpha
//     know the exact expected size), and grows incrementally so that the
//     allocation is proportional to data actually produced;
//   - every loop consumes input or output, so decoding time is bounded by
//     O(len(src) + maxOut);
//   - Huffman tables are validated (over-subscribed codes are rejected,
//     unused entries of incomplete codes decode as errors);
//   - truncated input yields the output produced so far plus ErrTruncated.
package inflate

import (
	"encoding/binary"
	"errors"
	"hash/adler32"
)

var (
	// ErrCorrupt reports malformed compressed data.
	ErrCorrupt = errors.New("inflate: corrupt data")
	// ErrTruncated reports that the input ended before the end of the
	// stream. The output produced so far is still returned.
	ErrTruncated = errors.New("inflate: truncated data")
	// ErrTooLarge reports that the stream would decode to more than the
	// allowed maximum. The first maxOut bytes are returned.
	ErrTooLarge = errors.New("inflate: output exceeds limit")
	// ErrChecksum reports a zlib Adler-32 mismatch. The output is returned.
	ErrChecksum = errors.New("inflate: checksum mismatch")
	// ErrDictionary reports a zlib stream that needs a preset dictionary.
	ErrDictionary = errors.New("inflate: preset dictionary not supported")
)

const (
	maxCodeBits  = 15
	primaryBits  = 9
	primarySize  = 1 << primaryBits
	primaryMask  = primarySize - 1
	maxLitLen    = 288
	maxDist      = 32
	numCLenCodes = 19
)

// entry layout: sym<<16 | link<<8 | nbits.
// nbits==0 marks an invalid (unused) code. For a link entry, sym is the
// subtable base and nbits the number of index bits of the subtable.
type huffTable struct {
	tab []uint32
}

// build constructs the decoding table for the given code lengths. It
// rejects over-subscribed codes. Incomplete codes are accepted; unused
// entries are invalid and decoding them reports corruption.
func (h *huffTable) build(lengths []uint8) error {
	var count [maxCodeBits + 1]int
	for _, l := range lengths {
		if l > maxCodeBits {
			return ErrCorrupt
		}
		count[l]++
	}
	count[0] = 0
	left := 1
	for i := 1; i <= maxCodeBits; i++ {
		left <<= 1
		left -= count[i]
		if left < 0 {
			return ErrCorrupt // over-subscribed
		}
	}
	var next [maxCodeBits + 2]int
	code := 0
	for i := 1; i <= maxCodeBits; i++ {
		code = (code + count[i-1]) << 1
		next[i] = code
	}
	// Assign canonical codes (reversed for LSB-first lookup).
	var codes [maxLitLen]uint16
	if len(lengths) > maxLitLen {
		return ErrCorrupt
	}
	for s, l := range lengths {
		if l == 0 {
			continue
		}
		c := next[l]
		next[l]++
		codes[s] = reverse(uint16(c), uint(l))
	}
	// Subtable sizes per primary prefix.
	var subBits [primarySize]uint8
	for s, l := range lengths {
		if l <= primaryBits {
			continue
		}
		p := codes[s] & primaryMask
		if b := l - primaryBits; b > subBits[p] {
			subBits[p] = b
		}
	}
	total := primarySize
	for _, b := range subBits {
		if b > 0 {
			total += 1 << b
		}
	}
	if cap(h.tab) >= total {
		h.tab = h.tab[:total]
		for i := range h.tab {
			h.tab[i] = 0
		}
	} else {
		h.tab = make([]uint32, total)
	}
	base := primarySize
	var subBase [primarySize]int
	for p, b := range subBits {
		if b > 0 {
			subBase[p] = base
			h.tab[p] = uint32(base)<<16 | 1<<8 | uint32(b)
			base += 1 << b
		}
	}
	for s, l := range lengths {
		if l == 0 {
			continue
		}
		c := int(codes[s])
		e := uint32(s)<<16 | uint32(l)
		if l <= primaryBits {
			for i := c; i < primarySize; i += 1 << l {
				h.tab[i] = e
			}
			continue
		}
		p := c & primaryMask
		sb := int(subBits[p])
		hi := c >> primaryBits
		step := 1 << (l - primaryBits)
		for i := hi; i < 1<<sb; i += step {
			h.tab[subBase[p]+i] = e
		}
	}
	return nil
}

func reverse(c uint16, n uint) uint16 {
	var r uint16
	for i := uint(0); i < n; i++ {
		r = r<<1 | c&1
		c >>= 1
	}
	return r
}

// bitReader reads LSB-first bits from a byte slice. Past the end it feeds
// zero bytes and counts them in over, so that truncation can be detected
// without branching on every bit.
type bitReader struct {
	src  []byte
	pos  int
	bits uint64
	n    uint
	over int
}

func (b *bitReader) refill() {
	b.bits &= 1<<b.n - 1
	if b.pos+8 <= len(b.src) {
		v := binary.LittleEndian.Uint64(b.src[b.pos:])
		b.bits |= v << b.n
		k := (63 - b.n) >> 3
		b.pos += int(k)
		b.n += k * 8
		return
	}
	for b.n <= 56 {
		var c byte
		if b.pos < len(b.src) {
			c = b.src[b.pos]
			b.pos++
		} else {
			b.over++
		}
		b.bits |= uint64(c) << b.n
		b.n += 8
	}
}

// overrun reports whether any of the synthetic zero bytes were consumed.
func (b *bitReader) overrun() bool { return b.over*8 > int(b.n) }

func (b *bitReader) need(n uint) uint32 {
	if b.n < n {
		b.refill()
	}
	v := uint32(b.bits & (1<<n - 1))
	b.bits >>= n
	b.n -= n
	return v
}

// alignBytes discards bits up to the next byte boundary and rewinds the
// reader so that pos is the next unread real byte. It returns false if the
// stream already over-ran.
func (b *bitReader) alignBytes() bool {
	drop := b.n % 8
	b.bits >>= drop
	b.n -= drop
	inBuf := int(b.n / 8)
	if inBuf < b.over {
		return false
	}
	b.pos -= inBuf - b.over
	b.bits, b.n, b.over = 0, 0, 0
	return true
}

func (b *bitReader) decode(h *huffTable) (int, bool) {
	if b.n < maxCodeBits {
		b.refill()
	}
	e := h.tab[b.bits&primaryMask]
	if e&(1<<8) != 0 {
		sb := e & 0xff
		idx := int(e>>16) + int((b.bits>>primaryBits)&(1<<sb-1))
		if idx >= len(h.tab) {
			return 0, false
		}
		e = h.tab[idx]
		if e&(1<<8) != 0 {
			return 0, false
		}
	}
	n := uint(e & 0xff)
	if n == 0 {
		return 0, false
	}
	b.bits >>= n
	b.n -= n
	return int(e >> 16), true
}

var (
	lenBase  = [29]uint16{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258}
	lenExtra = [29]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0}
	dstBase  = [30]uint32{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577}
	dstExtra = [30]uint8{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13}
	clenOrd  = [numCLenCodes]uint8{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}
)

var fixedLit, fixedDist huffTable

func init() {
	var l [maxLitLen]uint8
	for i := range l {
		switch {
		case i < 144:
			l[i] = 8
		case i < 256:
			l[i] = 9
		case i < 280:
			l[i] = 7
		default:
			l[i] = 8
		}
	}
	if err := fixedLit.build(l[:]); err != nil {
		panic("inflate: bad fixed table")
	}
	var d [30]uint8
	for i := range d {
		d[i] = 5
	}
	if err := fixedDist.build(d[:]); err != nil {
		panic("inflate: bad fixed table")
	}
}

type decoder struct {
	br     bitReader
	out    []byte
	n      int // bytes of out produced
	maxOut int
	lit    huffTable
	dist   huffTable
	clen   huffTable
}

// grow ensures room for at least k more bytes (bounded by maxOut).
func (d *decoder) grow(k int) {
	need := d.n + k
	if need > d.maxOut {
		need = d.maxOut
	}
	if need <= len(d.out) {
		return
	}
	nc := 2 * len(d.out)
	if nc < 4096 {
		nc = 4096
	}
	if nc < need {
		nc = need
	}
	if nc > d.maxOut {
		nc = d.maxOut
	}
	no := make([]byte, nc)
	copy(no, d.out[:d.n])
	d.out = no
}

// Inflate decompresses the raw DEFLATE stream in src, producing at most
// maxOut bytes. It returns the output, the number of input bytes consumed
// (meaningful only on success), and an error: nil, ErrCorrupt,
// ErrTruncated or ErrTooLarge. On error the output decoded so far is
// returned.
func Inflate(src []byte, maxOut int) ([]byte, int, error) {
	return inflateHint(src, maxOut, 0)
}

func inflateHint(src []byte, maxOut, hint int) ([]byte, int, error) {
	if maxOut < 0 {
		maxOut = 0
	}
	d := &decoder{br: bitReader{src: src}, maxOut: maxOut}
	if hint > 0 {
		if hint > maxOut {
			hint = maxOut
		}
		d.out = make([]byte, hint)
	}
	err := d.run()
	consumed := 0
	if err == nil {
		if !d.br.alignBytes() {
			err = ErrTruncated
		} else {
			consumed = d.br.pos
		}
	}
	return d.out[:d.n], consumed, err
}

func (d *decoder) run() error {
	for {
		final := d.br.need(1)
		typ := d.br.need(2)
		if d.br.overrun() {
			return ErrTruncated
		}
		var err error
		switch typ {
		case 0:
			err = d.stored()
		case 1:
			err = d.huffBlock(&fixedLit, &fixedDist)
		case 2:
			if err = d.dynamicTables(); err == nil {
				err = d.huffBlock(&d.lit, &d.dist)
			}
		default:
			err = ErrCorrupt
		}
		if err != nil {
			return err
		}
		if final == 1 {
			return nil
		}
	}
}

func (d *decoder) stored() error {
	if !d.br.alignBytes() {
		return ErrTruncated
	}
	src, p := d.br.src, d.br.pos
	if len(src)-p < 4 {
		d.br.pos = len(src)
		return ErrTruncated
	}
	ln := int(src[p]) | int(src[p+1])<<8
	nln := int(src[p+2]) | int(src[p+3])<<8
	p += 4
	if ln != ^nln&0xffff {
		return ErrCorrupt
	}
	avail := len(src) - p
	k := ln
	trunc := false
	if k > avail {
		k = avail
		trunc = true
	}
	tooLarge := false
	if d.n+k > d.maxOut {
		k = d.maxOut - d.n
		tooLarge = true
	}
	d.grow(k)
	copy(d.out[d.n:d.n+k], src[p:p+k])
	d.n += k
	d.br.pos = p + k
	switch {
	case tooLarge:
		return ErrTooLarge
	case trunc:
		return ErrTruncated
	}
	return nil
}

func (d *decoder) dynamicTables() error {
	br := &d.br
	hlit := int(br.need(5)) + 257
	hdist := int(br.need(5)) + 1
	hclen := int(br.need(4)) + 4
	if br.overrun() {
		return ErrTruncated
	}
	if hlit > 286 || hdist > 30 {
		return ErrCorrupt
	}
	var cl [numCLenCodes]uint8
	for i := 0; i < hclen; i++ {
		cl[clenOrd[i]] = uint8(br.need(3))
	}
	if br.overrun() {
		return ErrTruncated
	}
	if err := d.clen.build(cl[:]); err != nil {
		return err
	}
	var lens [maxLitLen + maxDist]uint8
	total := hlit + hdist
	for i := 0; i < total; {
		sym, ok := br.decode(&d.clen)
		if br.overrun() {
			return ErrTruncated
		}
		if !ok {
			return ErrCorrupt
		}
		var rep int
		var val uint8
		switch {
		case sym < 16:
			lens[i] = uint8(sym)
			i++
			continue
		case sym == 16:
			if i == 0 {
				return ErrCorrupt
			}
			val = lens[i-1]
			rep = 3 + int(br.need(2))
		case sym == 17:
			rep = 3 + int(br.need(3))
		default:
			rep = 11 + int(br.need(7))
		}
		if br.overrun() {
			return ErrTruncated
		}
		if i+rep > total {
			return ErrCorrupt
		}
		for ; rep > 0; rep-- {
			lens[i] = val
			i++
		}
	}
	if lens[256] == 0 {
		return ErrCorrupt // no end-of-block code
	}
	if err := d.lit.build(lens[:hlit]); err != nil {
		return err
	}
	return d.dist.build(lens[hlit:total])
}

func (d *decoder) huffBlock(lit, dist *huffTable) error {
	br := &d.br
	for {
		sym, ok := br.decode(lit)
		if br.overrun() {
			return ErrTruncated
		}
		if !ok {
			return ErrCorrupt
		}
		if sym < 256 {
			if d.n >= d.maxOut {
				return ErrTooLarge
			}
			if d.n >= len(d.out) {
				d.grow(1)
			}
			d.out[d.n] = byte(sym)
			d.n++
			continue
		}
		if sym == 256 {
			return nil
		}
		sym -= 257
		if sym >= len(lenBase) {
			return ErrCorrupt
		}
		length := int(lenBase[sym])
		if e := lenExtra[sym]; e > 0 {
			length += int(br.need(uint(e)))
		}
		dsym, ok := br.decode(dist)
		if br.overrun() {
			return ErrTruncated
		}
		if !ok || dsym >= len(dstBase) {
			return ErrCorrupt
		}
		distance := int(dstBase[dsym])
		if e := dstExtra[dsym]; e > 0 {
			distance += int(br.need(uint(e)))
		}
		if br.overrun() {
			return ErrTruncated
		}
		if distance > d.n {
			return ErrCorrupt
		}
		tooLarge := false
		if d.n+length > d.maxOut {
			length = d.maxOut - d.n
			tooLarge = true
		}
		d.grow(length)
		out := d.out
		s := d.n - distance
		if distance >= length {
			copy(out[d.n:d.n+length], out[s:s+length])
		} else {
			for i := 0; i < length; i++ {
				out[d.n+i] = out[s+i]
			}
		}
		d.n += length
		if tooLarge {
			return ErrTooLarge
		}
	}
}

// Zlib decompresses a zlib stream, producing at most maxOut bytes. If
// checkAdler is set, the trailing Adler-32 is verified (a missing trailer is
// reported as ErrTruncated, a mismatch as ErrChecksum; in both cases the
// output is complete and returned). sizeHint, if positive, preallocates the
// output buffer (it is clamped to maxOut).
func Zlib(src []byte, maxOut int, checkAdler bool, sizeHint int) ([]byte, error) {
	if len(src) < 2 {
		return nil, ErrTruncated
	}
	cmf, flg := src[0], src[1]
	if cmf&0x0f != 8 || cmf>>4 > 7 || (uint16(cmf)<<8|uint16(flg))%31 != 0 {
		return nil, ErrCorrupt
	}
	if flg&0x20 != 0 {
		return nil, ErrDictionary
	}
	out, n, err := inflateHint(src[2:], maxOut, sizeHint)
	if err != nil || !checkAdler {
		return out, err
	}
	t := src[2+n:]
	if len(t) < 4 {
		return out, ErrTruncated
	}
	want := uint32(t[0])<<24 | uint32(t[1])<<16 | uint32(t[2])<<8 | uint32(t[3])
	if adler32.Checksum(out) != want {
		return out, ErrChecksum
	}
	return out, nil
}
