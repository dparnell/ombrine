package gif

import "browser/imagecodec/internal/common"

const maxCodes = 4096

// lzwState holds the fixed-size code tables (no allocation proportional to
// input).
type lzwState struct {
	prefix [maxCodes]uint16
	suffix [maxCodes]byte
	first  [maxCodes]byte
	stack  [maxCodes + 1]byte
}

// rowEmitter maps the sequential pixel stream onto frame rows, handling
// interlacing, and forwards complete rows to the target.
type rowEmitter struct {
	t       target
	buf     []byte
	x       int
	y       int
	pass    int
	h       int
	rows    int
	done    bool
	inter   bool
	written int
}

var (
	ilStart = [4]int{0, 4, 2, 1}
	ilStep  = [4]int{8, 8, 4, 2}
)

func (e *rowEmitter) emit(p []byte) {
	for len(p) > 0 && !e.done {
		n := copy(e.buf[e.x:], p)
		p = p[n:]
		e.x += n
		if e.x == len(e.buf) {
			e.t.row(e.y, e.buf)
			e.rows++
			e.x = 0
			e.advance()
		}
	}
}

func (e *rowEmitter) advance() {
	if !e.inter {
		e.y++
		if e.y >= e.h {
			e.done = true
		}
		return
	}
	e.y += ilStep[e.pass]
	for e.y >= e.h {
		e.pass++
		if e.pass >= 4 {
			e.done = true
			return
		}
		e.y = ilStart[e.pass]
	}
}

// flushPartial forwards a partially filled row (truncated data).
func (e *rowEmitter) flushPartial() {
	if !e.done && e.x > 0 {
		e.t.row(e.y, e.buf[:e.x])
	}
}

// decodeFrame LZW-decodes f.data and sends rows to t. budget is the
// remaining number of pixels that may be decoded; the frame area is
// charged up front. It returns the number of complete rows.
func decodeFrame(f *frame, t target, budget *int64) (int, error) {
	if f.w <= 0 || f.h <= 0 {
		return 0, nil
	}
	area := int64(f.w) * int64(f.h)
	if area > *budget {
		return 0, common.Errorf(common.ErrLimit, "gif: decoded pixel budget exceeded")
	}
	*budget -= area
	e := &rowEmitter{t: t, buf: make([]byte, f.w), h: f.h, inter: f.interlace}
	st := new(lzwState)

	lw := uint(f.litWidth)
	clear := 1 << lw
	eoi := clear + 1
	width := lw + 1
	next := clear + 2
	prev := -1
	for i := 0; i < clear; i++ {
		st.suffix[i] = byte(i)
		st.first[i] = byte(i)
	}

	data := f.data
	pos := 0
	var bits uint32
	var nbits uint
	for !e.done {
		for nbits < width {
			if pos >= len(data) {
				e.flushPartial()
				return e.rows, nil
			}
			bits |= uint32(data[pos]) << nbits
			pos++
			nbits += 8
		}
		code := int(bits & (1<<width - 1))
		bits >>= width
		nbits -= width

		switch {
		case code == clear:
			width = lw + 1
			next = clear + 2
			prev = -1
			continue
		case code == eoi:
			e.flushPartial()
			return e.rows, nil
		}
		if prev < 0 {
			if code > clear {
				// First code after a clear must be a literal.
				e.flushPartial()
				return e.rows, nil
			}
			st.stack[0] = byte(code)
			e.emit(st.stack[:1])
			prev = code
			continue
		}
		var fc byte
		switch {
		case code < next:
			fc = st.first[code]
		case code == next:
			fc = st.first[prev]
		default:
			// Invalid code: stop decoding this frame (lenient, like
			// browsers that keep what was decoded).
			e.flushPartial()
			return e.rows, nil
		}
		if next < maxCodes {
			st.prefix[next] = uint16(prev)
			st.suffix[next] = fc
			st.first[next] = st.first[prev]
			next++
			if next == 1<<width && width < 12 {
				width++
			}
		}
		// Expand code onto the stack (from the end). prefix[c] < c for
		// every table entry, so this walk terminates; the counter bounds it
		// regardless.
		i := len(st.stack)
		c := code
		for steps := 0; c >= clear && steps < maxCodes; steps++ {
			if i <= 1 {
				break
			}
			i--
			st.stack[i] = st.suffix[c]
			c = int(st.prefix[c])
		}
		if i <= 0 {
			return e.rows, nil
		}
		i--
		st.stack[i] = byte(c)
		e.emit(st.stack[i:])
		prev = code
	}
	return e.rows, nil
}
