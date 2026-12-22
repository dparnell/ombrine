package zstd

import "math/bits"

const (
	maxHuffBits    = 11
	maxHuffSymbols = 256
)

// huffEntry is a Huffman decoding table entry indexed by the next
// maxBits bits of the stream.
type huffEntry struct {
	symbol uint8
	nbBits uint8
}

type huffTable struct {
	maxBits uint8
	entries []huffEntry
}

// readHuffTable parses a Huffman tree description (RFC 8878 section
// 4.2.1) and returns the number of bytes it occupied.
func (h *huffTable) read(src []byte, scratch *fseTable) (int, error) {
	if len(src) == 0 {
		return 0, errCorrupt("missing Huffman tree description")
	}
	var weights [maxHuffSymbols]uint8
	nw := 0
	header := int(src[0])
	var used int
	if header >= 128 {
		// Direct representation: 4 bits per weight.
		nw = header - 127
		nbytes := (nw + 1) / 2
		if 1+nbytes > len(src) {
			return 0, errCorrupt("truncated Huffman weights")
		}
		for i := 0; i < nw; i++ {
			b := src[1+i/2]
			if i&1 == 0 {
				weights[i] = b >> 4
			} else {
				weights[i] = b & 15
			}
		}
		used = 1 + nbytes
	} else {
		// FSE-compressed weights.
		if 1+header > len(src) || header == 0 {
			return 0, errCorrupt("truncated Huffman weights")
		}
		data := src[1 : 1+header]
		norm, alog, n, err := readNCount(data, 15, 6)
		if err != nil {
			return 0, err
		}
		if err := scratch.build(norm, alog); err != nil {
			return 0, err
		}
		var br revBits
		if err := br.init(data[n:]); err != nil {
			return 0, err
		}
		var s1, s2 fseState
		s1.init(scratch, &br)
		s2.init(scratch, &br)
		if br.overflow() {
			return 0, errCorrupt("Huffman weight stream too short")
		}
		// Two interleaved states; decoding stops when an update reads
		// past the start of the stream, after emitting the other state's
		// symbol.
		st := [2]*fseState{&s1, &s2}
		for i := 0; ; i ^= 1 {
			if nw >= maxHuffSymbols-1 {
				return 0, errCorrupt("too many Huffman weights")
			}
			weights[nw] = st[i].symbol()
			nw++
			st[i].update(&br)
			if br.overflow() {
				if nw >= maxHuffSymbols-1 {
					return 0, errCorrupt("too many Huffman weights")
				}
				weights[nw] = st[i^1].symbol()
				nw++
				break
			}
		}
		used = 1 + header
	}
	if nw >= maxHuffSymbols {
		return 0, errCorrupt("too many Huffman weights")
	}
	// The last symbol's weight is implied: the total must reach the next
	// power of two.
	total := uint32(0)
	for i := 0; i < nw; i++ {
		w := weights[i]
		if w > maxHuffBits {
			return 0, errCorrupt("Huffman weight too large")
		}
		if w > 0 {
			total += 1 << (w - 1)
		}
	}
	if total == 0 {
		return 0, errCorrupt("Huffman weights all zero")
	}
	maxBits := uint(bits.Len32(total)) // floor(log2(total)) + 1
	if maxBits > maxHuffBits {
		return 0, errCorrupt("Huffman code too long")
	}
	rest := uint32(1)<<maxBits - total
	if rest == 0 || rest&(rest-1) != 0 {
		return 0, errCorrupt("Huffman weights do not form a complete tree")
	}
	weights[nw] = uint8(bits.Len32(rest)) // log2(rest) + 1
	nw++

	h.maxBits = uint8(maxBits)
	size := 1 << maxBits
	if cap(h.entries) >= size {
		h.entries = h.entries[:size]
	} else {
		h.entries = make([]huffEntry, size)
	}
	// Symbols are laid out in increasing weight order (longest codes
	// first), by symbol value within a weight.
	pos := 0
	for w := uint(1); w <= maxBits; w++ {
		span := 1 << (w - 1)
		nb := uint8(maxBits + 1 - w)
		for s := 0; s < nw; s++ {
			if uint(weights[s]) != w {
				continue
			}
			if pos+span > size {
				return 0, errCorrupt("Huffman table overflow")
			}
			for k := 0; k < span; k++ {
				h.entries[pos+k] = huffEntry{symbol: uint8(s), nbBits: nb}
			}
			pos += span
		}
	}
	if pos != size {
		return 0, errCorrupt("Huffman table incomplete")
	}
	return used, nil
}

// decodeStream decodes len(dst) symbols from one backward Huffman
// stream, which must be consumed exactly.
func (h *huffTable) decodeStream(dst, src []byte) error {
	var br revBits
	if err := br.init(src); err != nil {
		return err
	}
	mb := uint(h.maxBits)
	for i := range dst {
		e := h.entries[br.peek(mb)]
		dst[i] = e.symbol
		br.pos -= int(e.nbBits)
		if br.pos < 0 {
			return errCorrupt("Huffman stream overrun")
		}
	}
	if !br.finished() {
		return errCorrupt("Huffman stream not fully consumed")
	}
	return nil
}
