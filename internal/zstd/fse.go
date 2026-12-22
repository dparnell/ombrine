package zstd

import "math/bits"

// fseEntry is one state of an FSE decoding table.
type fseEntry struct {
	symbol  uint8
	nbBits  uint8
	newBase uint16
}

// fseTable is an FSE decoding table (RFC 8878 section 4.1).
type fseTable struct {
	accuracyLog uint8
	states      []fseEntry
}

// readNCount parses an FSE table description from the start of src. It
// returns the normalized counts (-1 = "less than one"), the accuracy log
// and the number of bytes consumed.
func readNCount(src []byte, maxSymbol int, maxLog uint) ([]int16, uint, int, error) {
	if len(src) == 0 {
		return nil, 0, 0, errCorrupt("empty FSE table description")
	}
	r := fwdBits{src: src}
	alog := uint(r.peek(4)) + 5
	r.skip(4)
	if alog > maxLog {
		return nil, 0, 0, errCorrupt("FSE accuracy log too large")
	}
	norm := make([]int16, maxSymbol+1)
	remaining := int32(1<<alog) + 1
	threshold := int32(1 << alog)
	nbBits := alog + 1
	sym := 0
	for remaining > 1 {
		if sym > maxSymbol {
			return nil, 0, 0, errCorrupt("FSE table has too many symbols")
		}
		if r.overrun() {
			return nil, 0, 0, errCorrupt("truncated FSE table description")
		}
		max := 2*threshold - 1 - remaining
		var count int32
		low := int32(r.peek(nbBits - 1))
		if low < max {
			count = low
			r.skip(nbBits - 1)
		} else {
			count = int32(r.peek(nbBits))
			if count >= threshold {
				count -= max
			}
			r.skip(nbBits)
		}
		count-- // probability; -1 means "less than 1"
		if count < 0 {
			remaining--
		} else {
			remaining -= count
		}
		if remaining < 1 {
			return nil, 0, 0, errCorrupt("FSE probabilities exceed table size")
		}
		norm[sym] = int16(count)
		sym++
		if count == 0 {
			// Zero probability: followed by 2-bit repeat flags.
			for {
				if r.overrun() {
					return nil, 0, 0, errCorrupt("truncated FSE table description")
				}
				rep := int(r.peek(2))
				r.skip(2)
				sym += rep
				if sym > maxSymbol+1 {
					return nil, 0, 0, errCorrupt("FSE zero run past last symbol")
				}
				if rep != 3 {
					break
				}
			}
		}
		for remaining < threshold && nbBits > 1 {
			nbBits--
			threshold >>= 1
		}
	}
	if remaining != 1 || r.overrun() {
		return nil, 0, 0, errCorrupt("invalid FSE table description")
	}
	return norm, alog, r.bytesUsed(), nil
}

// build fills t from normalized counts (RFC 8878 section 4.1.1).
func (t *fseTable) build(norm []int16, alog uint) error {
	size := 1 << alog
	if cap(t.states) >= size {
		t.states = t.states[:size]
	} else {
		t.states = make([]fseEntry, size)
	}
	t.accuracyLog = uint8(alog)
	var next [256]uint16
	high := size - 1
	total := 0
	for s, c := range norm {
		switch {
		case c == -1:
			if high < 0 {
				return errCorrupt("FSE table overfull")
			}
			t.states[high].symbol = uint8(s)
			high--
			next[s] = 1
			total++
		case c > 0:
			next[s] = uint16(c)
			total += int(c)
		}
	}
	if total != size {
		return errCorrupt("FSE probabilities do not sum to table size")
	}
	step := size>>1 + size>>3 + 3
	mask := size - 1
	pos := 0
	for s, c := range norm {
		for i := 0; i < int(c); i++ {
			t.states[pos].symbol = uint8(s)
			pos = (pos + step) & mask
			for pos > high {
				pos = (pos + step) & mask
			}
		}
	}
	if pos != 0 {
		return errCorrupt("FSE spread failed")
	}
	for u := range t.states {
		s := t.states[u].symbol
		ns := next[s]
		next[s]++
		if ns == 0 {
			return errCorrupt("FSE state overflow")
		}
		nb := alog - uint(bits.Len16(ns)-1)
		t.states[u].nbBits = uint8(nb)
		t.states[u].newBase = uint16(int(ns)<<nb - size)
	}
	return nil
}

// buildRLE makes a table that always yields sym and reads no bits.
func (t *fseTable) buildRLE(sym uint8) {
	t.accuracyLog = 0
	t.states = append(t.states[:0], fseEntry{symbol: sym})
}

// fseState is a decoder position in an FSE table.
type fseState struct {
	t     *fseTable
	state uint32
}

func (s *fseState) init(t *fseTable, br *revBits) {
	s.t = t
	s.state = uint32(br.read(uint(t.accuracyLog)))
}

func (s *fseState) symbol() uint8 { return s.t.states[s.state].symbol }

func (s *fseState) update(br *revBits) {
	e := s.t.states[s.state]
	s.state = uint32(e.newBase) + uint32(br.read(uint(e.nbBits)))
}

// Predefined distributions (RFC 8878 section 3.1.1.3.2.2).
var (
	llDefaultNorm = []int16{4, 3, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1,
		2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 2, 1, 1, 1, 1, 1,
		-1, -1, -1, -1}
	mlDefaultNorm = []int16{1, 4, 3, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, -1,
		-1, -1, -1, -1, -1}
	ofDefaultNorm = []int16{1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, -1, -1, -1, -1, -1}

	llDefault, mlDefault, ofDefault fseTable
)

func init() {
	for _, d := range []struct {
		t    *fseTable
		norm []int16
		log  uint
	}{{&llDefault, llDefaultNorm, 6}, {&mlDefault, mlDefaultNorm, 6}, {&ofDefault, ofDefaultNorm, 5}} {
		if err := d.t.build(d.norm, d.log); err != nil {
			panic("zstd: bad predefined table: " + err.Error())
		}
	}
}
