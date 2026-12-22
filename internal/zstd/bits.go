package zstd

import (
	"encoding/binary"
	"math/bits"
)

// fwdBits reads a little-endian bit stream forwards (FSE table
// descriptions).
type fwdBits struct {
	src []byte
	pos int // bit position
}

// peek returns the next n (<= 32) bits without consuming them; bits past
// the end read as zero.
func (r *fwdBits) peek(n uint) uint32 {
	return uint32(bitsAt(r.src, r.pos, n))
}

func (r *fwdBits) skip(n uint) { r.pos += int(n) }

// overrun reports whether more bits were consumed than exist.
func (r *fwdBits) overrun() bool { return r.pos > len(r.src)*8 }

// bytesUsed returns the number of whole bytes touched so far.
func (r *fwdBits) bytesUsed() int { return (r.pos + 7) / 8 }

// bitsAt returns n (<= 56) bits of src starting at bit position p (LSB
// first); bits outside src read as zero.
func bitsAt(src []byte, p int, n uint) uint64 {
	if n == 0 {
		return 0
	}
	b := p >> 3
	var v uint64
	if b >= 0 && b+8 <= len(src) {
		v = binary.LittleEndian.Uint64(src[b:])
	} else {
		for i := 0; i < 8; i++ {
			if j := b + i; j >= 0 && j < len(src) {
				v |= uint64(src[j]) << (8 * i)
			}
		}
	}
	return (v >> uint(p&7)) & (1<<n - 1)
}

// revBits reads a zstd "backward" bit stream: the stream was written
// LSB-first and is consumed starting from its last written bit. The final
// byte carries a 1 marker bit above the last bit of data.
type revBits struct {
	src []byte
	pos int // number of unread bits; reads past the start yield zeros and drive pos negative
}

// init sets up a backward stream over src. It fails if src is empty or
// its last byte is zero (no marker bit).
func (r *revBits) init(src []byte) error {
	if len(src) == 0 {
		return errCorrupt("empty bit stream")
	}
	last := src[len(src)-1]
	if last == 0 {
		return errCorrupt("bit stream without end marker")
	}
	r.src = src
	r.pos = (len(src)-1)*8 + bits.Len8(last) - 1
	return nil
}

// read consumes n (<= 56) bits.
func (r *revBits) read(n uint) uint64 {
	if n == 0 {
		return 0
	}
	r.pos -= int(n)
	if r.pos >= 0 {
		return bitsAt(r.src, r.pos, n)
	}
	// Partially or wholly before the start: the missing low bits are 0.
	under := -r.pos
	if under >= int(n) {
		return 0
	}
	return bitsAt(r.src, 0, n-uint(under)) << uint(under)
}

// peek returns the next n bits without consuming them.
func (r *revBits) peek(n uint) uint64 {
	p := r.pos
	v := r.read(n)
	r.pos = p
	return v
}

func (r *revBits) overflow() bool { return r.pos < 0 }
func (r *revBits) finished() bool { return r.pos == 0 }
