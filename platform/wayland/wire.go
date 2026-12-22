//go:build linux

package wayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"syscall"
)

// Wayland messages use the host byte order.
var ne = binary.NativeEndian

// Wire-format limits (libwayland uses the same 4096-byte message cap).
const (
	maxMessageSize = 4096
	headerSize     = 8
	maxFDsQueued   = 128 // fds received but not yet consumed by a message
	maxArgs        = 32
)

// Errors returned by the decoder.
var (
	errShortMessage = errors.New("wayland: truncated message")
	errBadString    = errors.New("wayland: malformed string")
	errNullArg      = errors.New("wayland: null value for non-nullable argument")
	errNoFD         = errors.New("wayland: message references a file descriptor that was not received")
	errBadSignature = errors.New("wayland: bad signature")
)

// header is a decoded message header.
type header struct {
	obj    uint32
	opcode uint16
	size   int // total size including the header
}

// parseHeader decodes and validates a message header.
func parseHeader(b []byte) (header, error) {
	if len(b) < headerSize {
		return header{}, errShortMessage
	}
	w := ne.Uint32(b[4:])
	h := header{obj: ne.Uint32(b), opcode: uint16(w), size: int(w >> 16)}
	if h.size < headerSize || h.size > maxMessageSize || h.size%4 != 0 {
		return header{}, fmt.Errorf("wayland: bad message size %d", h.size)
	}
	return h, nil
}

// arg is one decoded message argument.
type arg struct {
	u    uint32 // i (as bits), u, f (raw 24.8), o, n
	s    string // s
	a    []byte // a (aliases the message buffer; copy to keep)
	fd   int    // h; -1 once taken by a handler
	null bool   // nullable s/o that was null
}

func (a arg) i() int32          { return int32(a.u) }
func (a arg) fixed() float64    { return float64(int32(a.u)) / 256 }
func fixedFrom(v float64) int32 { return int32(math.Round(v * 256)) }

// fdQueue holds file descriptors received with SCM_RIGHTS that have not
// yet been consumed by a message.
type fdQueue struct{ fds []int }

func (q *fdQueue) push(fds []int) error {
	if len(q.fds)+len(fds) > maxFDsQueued {
		for _, fd := range fds {
			syscall.Close(fd)
		}
		return errors.New("wayland: too many file descriptors queued")
	}
	q.fds = append(q.fds, fds...)
	return nil
}

func (q *fdQueue) pop() (int, bool) {
	if len(q.fds) == 0 {
		return -1, false
	}
	fd := q.fds[0]
	q.fds = q.fds[1:]
	if len(q.fds) == 0 {
		q.fds = nil
	}
	return fd, true
}

func (q *fdQueue) closeAll() {
	for _, fd := range q.fds {
		syscall.Close(fd)
	}
	q.fds = nil
}

// decodeArgs decodes the body of a message (after the 8-byte header)
// according to a libwayland-style signature: i int, u uint, f fixed,
// s string, o object, n new_id, a array, h fd; '?' makes the following
// s or o nullable. File descriptors are taken from fds in order. On error
// any fds already taken for this message are closed. Every length is
// bounds-checked against the message.
func decodeArgs(body []byte, sig string, fds *fdQueue) (args []arg, err error) {
	off := 0
	nullable := false
	defer func() {
		if err != nil {
			closeArgFDs(args)
			args = nil
		}
	}()
	for i := 0; i < len(sig); i++ {
		c := sig[i]
		if c == '?' {
			nullable = true
			continue
		}
		if len(args) >= maxArgs {
			return args, errBadSignature
		}
		var a arg
		a.fd = -1
		switch c {
		case 'i', 'u', 'f', 'o', 'n':
			if off+4 > len(body) {
				return args, errShortMessage
			}
			a.u = ne.Uint32(body[off:])
			off += 4
			if c == 'o' && a.u == 0 {
				if !nullable {
					return args, errNullArg
				}
				a.null = true
			}
			if c == 'n' && a.u == 0 {
				return args, errNullArg
			}
		case 's', 'a':
			if off+4 > len(body) {
				return args, errShortMessage
			}
			n := ne.Uint32(body[off:])
			off += 4
			if uint64(n) > uint64(len(body)-off) {
				return args, errShortMessage
			}
			ln := int(n)
			padded := (ln + 3) &^ 3
			if padded > len(body)-off {
				return args, errShortMessage
			}
			data := body[off : off+ln]
			off += padded
			if c == 'a' {
				a.a = data
				break
			}
			if ln == 0 {
				if !nullable {
					return args, errNullArg
				}
				a.null = true
				break
			}
			if data[ln-1] != 0 {
				return args, errBadString
			}
			a.s = string(data[:ln-1])
		case 'h':
			fd, ok := fds.pop()
			if !ok {
				return args, errNoFD
			}
			a.fd = fd
		default:
			return args, errBadSignature
		}
		nullable = false
		args = append(args, a)
	}
	if off != len(body) {
		return args, fmt.Errorf("wayland: %d trailing bytes in message", len(body)-off)
	}
	return args, nil
}

// closeArgFDs closes every fd argument not taken by a handler.
func closeArgFDs(args []arg) {
	for i := range args {
		if args[i].fd >= 0 {
			syscall.Close(args[i].fd)
			args[i].fd = -1
		}
	}
}

// msg builds an outgoing message (request, or event in test servers).
type msg struct {
	b   []byte
	fds []int
	err error
}

func newMsg(obj uint32, opcode uint16) *msg {
	m := &msg{b: make([]byte, headerSize, 64)}
	ne.PutUint32(m.b, obj)
	ne.PutUint32(m.b[4:], uint32(opcode))
	return m
}

func (m *msg) u32(v uint32) *msg    { m.b = ne.AppendUint32(m.b, v); return m }
func (m *msg) i32(v int32) *msg     { return m.u32(uint32(v)) }
func (m *msg) fixed(v float64) *msg { return m.i32(fixedFrom(v)) }

// str appends a non-null string (a NUL terminator is added; embedded NULs
// truncate it).
func (m *msg) str(s string) *msg {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			s = s[:i]
			break
		}
	}
	m.u32(uint32(len(s) + 1))
	m.b = append(m.b, s...)
	m.b = append(m.b, 0)
	m.pad()
	return m
}

// nullStr appends a null string.
func (m *msg) nullStr() *msg { return m.u32(0) }

func (m *msg) array(p []byte) *msg {
	m.u32(uint32(len(p)))
	m.b = append(m.b, p...)
	m.pad()
	return m
}

func (m *msg) fd(fd int) *msg { m.fds = append(m.fds, fd); return m }

func (m *msg) pad() {
	for len(m.b)%4 != 0 {
		m.b = append(m.b, 0)
	}
}

// finish fills in the size field and checks the limits.
func (m *msg) finish() ([]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	if len(m.b) > maxMessageSize {
		return nil, fmt.Errorf("wayland: message of %d bytes exceeds the %d-byte limit", len(m.b), maxMessageSize)
	}
	w := ne.Uint32(m.b[4:])
	ne.PutUint32(m.b[4:], uint32(len(m.b))<<16|w&0xffff)
	return m.b, nil
}
