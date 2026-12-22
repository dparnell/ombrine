package x11

// Adversarial tests written during the security review of the X11 client.
// The server side of each test is a scripted (and usually misbehaving)
// peer on a net.Pipe; none of them needs a real display.

import (
	"errors"
	"image"
	"math/rand"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"browser/platform/internal/ptypes"
)

// reviewWindow builds a Window on a fake connection the way newWindow
// does, without the setup round trips.
func reviewWindow(c *conn, pf *pixfmt) *Window {
	w := &Window{c: c, id: 0x200001, gc: 0x200002, depth: pf.depth, pf: pf, w: 100, h: 100,
		events: make(chan ptypes.Event, 256), closing: make(chan struct{}), done: make(chan struct{})}
	w.atoms = atomSet{wmProtocols: 300, wmDeleteWindow: 301, netWMPing: 302, netWMName: 303, netWMIconName: 304,
		utf8String: 305, clipboard: 310, targets: 311, text: 312, incr: 313, clipProp: 320, wmHints: 321}
	w.clip.notify = make(chan [32]byte, 4)
	w.km = fakeKeymap()
	c.setIntercept(func(ev *[32]byte) bool {
		if ev[0]&0x7f == evSelectionNotify && le.Uint32(ev[8:]) == w.id {
			select {
			case w.clip.notify <- *ev:
			default:
			}
			return true
		}
		return false
	})
	go w.eventLoop()
	return w
}

// reviewTimeouts shortens the reply timeout for tests whose fake server
// deliberately leaves requests unanswered.
func reviewTimeouts(t *testing.T, reply time.Duration) {
	old := replyTimeout
	replyTimeout = reply
	t.Cleanup(func() { replyTimeout = old })
}

// replyFocus answers a GetInputFocus request (used by conn.sync).
func replyFocus(srv net.Conn, seq int) {
	r := make([]byte, 32)
	r[0] = 1
	le.PutUint16(r[2:], uint16(seq))
	le.PutUint32(r[8:], uint32(seq))
	srv.Write(r)
}

func reviewPixfmt(t *testing.T, depth, bpp, pad byte) *pixfmt {
	t.Helper()
	v := VisualType{Class: visualTrueColor, RedMask: 0xff0000, GreenMask: 0xff00, BlueMask: 0xff}
	if bpp == 16 {
		v = VisualType{Class: visualTrueColor, RedMask: 0xf800, GreenMask: 0x07e0, BlueMask: 0x001f}
	}
	pf, err := newPixfmt(depth, v, []Format{{Depth: depth, BitsPerPixel: bpp, ScanlinePad: pad}}, false)
	if err != nil {
		t.Fatal(err)
	}
	return pf
}

// Servers may advertise a scanline pad of 8 or 16 bits. Image rows are
// then not multiples of 4 bytes, but every request still has to be: the
// PutImage data must be padded, not rejected as an "internal error".
func TestReviewPresentScanlinePad(t *testing.T) {
	for _, tc := range []struct {
		depth, bpp, pad byte
		w, h            int
	}{
		{24, 24, 8, 7, 3}, {24, 24, 8, 5, 1}, {16, 16, 16, 7, 3}, {16, 16, 8, 3, 3}, {24, 32, 8, 7, 3}, {24, 24, 32, 7, 3},
		{24, 24, 8, 3000, 9}, // several chunks without BIG-REQUESTS
	} {
		pf := reviewPixfmt(t, tc.depth, tc.bpp, tc.pad)
		type put struct{ reqLen, w, h, dataLen int }
		got := make(chan put, 64)
		c, err := fakeServer(t, func(srv net.Conn) {
			for seq := 1; ; seq++ {
				b, err := readReq(srv)
				if err != nil {
					return
				}
				switch b[0] {
				case opPutImage:
					got <- put{len(b), int(le.Uint16(b[12:])), int(le.Uint16(b[14:])), len(b) - 24}
				case opGetInputFocus:
					replyFocus(srv, seq)
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		w := reviewWindow(c, pf)
		img := image.NewRGBA(image.Rect(0, 0, tc.w, tc.h))
		if err := w.Present(img, img.Rect); err != nil {
			t.Errorf("%d bpp, pad %d, %dx%d: Present: %v", tc.bpp, tc.pad, tc.w, tc.h, err)
		}
		if err := c.sync(); err != nil { // the server has read every PutImage
			t.Errorf("%d bpp, pad %d: sync: %v", tc.bpp, tc.pad, err)
		}
		rows := 0
	collect:
		for {
			select {
			case p := <-got:
				stride := pf.stride(p.w)
				if p.reqLen%4 != 0 || p.dataLen < stride*p.h || p.dataLen >= stride*p.h+4 || p.reqLen > c.maxRequestBytes() {
					t.Errorf("%d bpp, pad %d: PutImage %dx%d with %d data bytes (stride %d), request %d bytes",
						tc.bpp, tc.pad, p.w, p.h, p.dataLen, stride, p.reqLen)
				}
				if p.w == tc.w {
					rows += p.h
				}
			case <-time.After(100 * time.Millisecond):
				break collect
			}
			if rows == tc.h {
				break
			}
		}
		if rows != tc.h {
			t.Errorf("%d bpp, pad %d: server received %d of %d rows", tc.bpp, tc.pad, rows, tc.h)
		}
		c.close()
		<-w.done
	}
}

// A reply header that merely announces a huge body must not make the
// client allocate that much before the bytes exist.
func TestReviewReplyLengthAllocation(t *testing.T) {
	c, err := fakeServer(t, func(srv net.Conn) {
		readReq(srv)
		r := make([]byte, 32)
		r[0] = 1
		le.PutUint16(r[2:], 1)
		le.PutUint32(r[4:], (maxReplyBytes-4096)/4)
		srv.Write(r)
		srv.Write(make([]byte, 1000))
		// ... and then the connection dies.
	})
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := c.roundTrip(newReq(opGetInputFocus, 0, 0)); err == nil {
		t.Error("truncated reply accepted")
	}
	runtime.ReadMemStats(&after)
	if d := after.TotalAlloc - before.TotalAlloc; d > 8<<20 {
		t.Errorf("a 32-byte reply header made the client allocate %d MiB", d>>20)
	}
	c.close()

	// An honest large reply still arrives intact.
	const words = 700000
	c, err = fakeServer(t, func(srv net.Conn) {
		readReq(srv)
		r := make([]byte, 32+4*words)
		r[0] = 1
		le.PutUint16(r[2:], 1)
		le.PutUint32(r[4:], words)
		for i := 32; i < len(r); i++ {
			r[i] = byte(i * 7)
		}
		srv.Write(r)
		readReq(srv)
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.roundTrip(newReq(opGetInputFocus, 0, 0))
	if err != nil || len(data) != 32+4*words {
		t.Fatalf("large reply: %d bytes, %v", len(data), err)
	}
	for i := 32; i < len(data); i += 4099 {
		if data[i] != byte(i*7) {
			t.Fatalf("large reply corrupted at %d", i)
		}
	}
	c.close()
}

// The property named in a SelectionNotify comes from another client. Only
// the property we asked for may be read (and deleted) from our window,
// and the returned text is capped.
func TestReviewClipboardHostileOwner(t *testing.T) {
	var badGet atomic.Int32
	var mode atomic.Int32 // 0: wrong property, 1: oversized value
	c, err := fakeServer(t, func(srv net.Conn) {
		seq := 0
		for {
			b, err := readReq(srv)
			if err != nil {
				return
			}
			seq++
			switch b[0] {
			case opConvertSelection:
				ev := make([]byte, 32)
				ev[0] = evSelectionNotify
				copy(ev[8:], b[4:8])    // requestor
				copy(ev[12:], b[8:12])  // selection
				copy(ev[16:], b[12:16]) // target
				if mode.Load() == 0 {
					le.PutUint32(ev[20:], atomWMName) // not the property we named
				} else {
					copy(ev[20:], b[16:20])
				}
				srv.Write(ev)
			case opGetProperty:
				if le.Uint32(b[8:]) != 320 {
					badGet.Add(1)
				}
				n := 16
				if mode.Load() == 1 {
					n = maxClipboardBytes + 4096
				}
				r := make([]byte, 32+n)
				r[0], r[1] = 1, 8
				le.PutUint16(r[2:], uint16(seq))
				le.PutUint32(r[4:], uint32(n/4))
				le.PutUint32(r[8:], 305)
				le.PutUint32(r[16:], uint32(n))
				for i := 32; i < len(r); i++ {
					r[i] = 'x'
				}
				srv.Write(r)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	w := reviewWindow(c, reviewPixfmt(t, 24, 32, 32))
	reviewTimeouts(t, 2*time.Second)
	if s, err := w.ReadClipboard(); err != ErrClipboardEmpty {
		t.Errorf("SelectionNotify naming a foreign property: got %q, %v", s, err)
	}
	if n := badGet.Load(); n != 0 {
		t.Errorf("client read/deleted %d properties it never asked for", n)
	}
	mode.Store(1)
	s, err := w.ReadClipboard()
	if err == nil && len(s) > maxClipboardBytes {
		t.Errorf("clipboard text of %d bytes exceeds the %d cap", len(s), maxClipboardBytes)
	}
	c.close()
	<-w.done
}

// Close must come back promptly even when the server has stopped reading
// and another goroutine is stuck in a write, and pending round trips must
// be released.
func TestReviewCloseWithStalledServer(t *testing.T) {
	stall := make(chan struct{})
	c, err := fakeServer(t, func(srv net.Conn) {
		<-stall // never read, never reply
	})
	if err != nil {
		t.Fatal(err)
	}
	defer close(stall)
	w := reviewWindow(c, reviewPixfmt(t, 24, 32, 32))
	errs := make(chan error, 3)
	go func() { // blocks in write: the pipe has no reader
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		errs <- w.Present(img, img.Rect)
	}()
	go func() { _, err := c.roundTrip(newReq(opGetInputFocus, 0, 0)); errs <- err }()
	go func() { w.SetTitle("x"); errs <- c.sync() }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	closed := make(chan struct{})
	go func() { w.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(8 * time.Second):
		t.Fatal("Close blocked behind a stalled server")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Close took %v", d)
	}
	for i := 0; i < 3; i++ {
		select {
		case err := <-errs:
			if err == nil {
				t.Error("request on a dead connection succeeded")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a pending request was not released by Close")
		}
	}
	if _, ok := <-w.Events(); ok {
		t.Error("event channel still open after Close")
	}
	if err := w.Present(image.NewRGBA(image.Rect(0, 0, 2, 2)), image.Rect(0, 0, 2, 2)); !errors.Is(err, ErrClosed) {
		t.Errorf("Present after Close: %v", err)
	}
}

// 16-bit sequence numbers wrap; replies must still find their request
// after more than 65536 requests without replies.
func TestReviewSequenceWraparound(t *testing.T) {
	c, err := fakeServer(t, func(srv net.Conn) {
		seq := 0
		for {
			b, err := readReq(srv)
			if err != nil {
				return
			}
			seq++
			if b[0] == opGetInputFocus {
				replyFocus(srv, seq) // focus field: full sequence, for checking
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	for round := 0; round < 3; round++ {
		for i := 0; i < 70000; i++ {
			if err := c.sendVoid(newReq(opBell, 0, 0)); err != nil {
				t.Fatal(err)
			}
		}
		// Pipelined reply requests straddling the wrap.
		var cks [5]*cookie
		for i := range cks {
			if cks[i], err = c.send(newReq(opGetInputFocus, 0, 0), nil, true); err != nil {
				t.Fatal(err)
			}
		}
		for i, ck := range cks {
			data, err := c.wait(ck)
			if err != nil {
				t.Fatalf("round %d reply %d: %v", round, i, err)
			}
			if got := uint64(le.Uint32(data[8:])); got != ck.seq {
				t.Fatalf("round %d reply %d: got the reply of request %d, want %d", round, i, got, ck.seq)
			}
		}
	}
	c.mu.Lock()
	n := len(c.pending)
	c.mu.Unlock()
	if n != 0 {
		t.Errorf("%d cookies left pending", n)
	}
}

// A server that answers every request with random garbage and floods
// random events must not be able to panic, deadlock or stall the client.
func TestReviewRandomServer(t *testing.T) {
	reviewTimeouts(t, 150*time.Millisecond)
	for seed := int64(1); seed <= 12; seed++ {
		rng := rand.New(rand.NewSource(seed))
		var rmu sync.Mutex
		rnd := func(n int) int { rmu.Lock(); defer rmu.Unlock(); return rng.Intn(n) }
		fill := func(b []byte) { rmu.Lock(); rng.Read(b); rmu.Unlock() }
		expectsReply := map[byte]bool{opGetInputFocus: true, opGetKeyboardMapping: true, opGetModifierMapping: true,
			opGetProperty: true, opInternAtom: true, opQueryExtension: true, opGetSelectionOwner: true, opGetImage: true,
			opGetGeometry: true}
		winID := uint32(0x200001)
		c, err := fakeServer(t, func(srv net.Conn) {
			var wmu sync.Mutex
			write := func(b []byte) { wmu.Lock(); srv.Write(b); wmu.Unlock() }
			stop := make(chan struct{})
			defer close(stop)
			go func() { // event flood
				for i := 0; i < 3000; i++ {
					select {
					case <-stop:
						return
					default:
					}
					ev := make([]byte, 32)
					fill(ev)
					ev[0] = byte(2 + rnd(34))
					if rnd(4) == 0 {
						ev[0] |= 0x80
					}
					if ev[0]&0x7f == evGenericEvent {
						n := rnd(64)
						le.PutUint32(ev[4:], uint32(n))
						ev = append(ev, make([]byte, 4*n)...)
					}
					// Aim most events at our window in whichever field the event uses.
					for _, off := range []int{4, 8, 12} {
						if rnd(2) == 0 && ev[0]&0x7f != evGenericEvent {
							le.PutUint32(ev[off:], winID)
						}
					}
					if ev[0]&0x7f == evClientMessage && rnd(2) == 0 {
						ev[1] = 32
						le.PutUint32(ev[4:], winID)
						le.PutUint32(ev[8:], 300)
						le.PutUint32(ev[12:], uint32(301+rnd(2)))
					}
					if ev[0]&0x7f == evMappingNotify {
						ev[4] = byte(rnd(3))
					}
					if ev[0]&0x7f == evSelectionRequest && rnd(2) == 0 {
						le.PutUint32(ev[8:], winID)
						le.PutUint32(ev[16:], 310)
						le.PutUint32(ev[20:], uint32([]int{311, 305, 312, atomString}[rnd(4)]))
					}
					write(ev)
				}
			}()
			seq := 0
			for {
				b, err := readReq(srv)
				if err != nil {
					return
				}
				seq++
				switch {
				case b[0] == opConvertSelection:
					ev := make([]byte, 32)
					fill(ev)
					ev[0] = evSelectionNotify
					copy(ev[8:], b[4:20])
					if rnd(3) == 0 {
						le.PutUint32(ev[20:], uint32(rnd(400)))
					}
					write(ev)
				case expectsReply[b[0]] || b[0] >= 128:
					switch rnd(10) {
					case 0: // X error instead of a reply
						e := make([]byte, 32)
						fill(e)
						e[0] = 0
						le.PutUint16(e[2:], uint16(seq))
						write(e)
					case 1: // reply for some other sequence number
						r := make([]byte, 32)
						r[0] = 1
						le.PutUint16(r[2:], uint16(seq+rnd(5)-2))
						write(r)
						r[2], r[3] = byte(seq), byte(seq>>8)
						write(r)
					default:
						n := rnd(600)
						r := make([]byte, 32+4*n)
						fill(r)
						r[0] = 1
						le.PutUint16(r[2:], uint16(seq))
						le.PutUint32(r[4:], uint32(n))
						write(r)
					}
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		c.logf = func(string, ...any) {}
		c.enableBigRequests() // as newWindow does, before any other goroutine uses c
		w := reviewWindow(c, reviewPixfmt(t, 24, 32, 32))
		w.clip.mu.Lock()
		w.clip.owned, w.clip.text = true, "clip text"
		w.clip.mu.Unlock()
		drained := make(chan int)
		go func() {
			n := 0
			for range w.Events() {
				n++
			}
			drained <- n
		}()
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			img := image.NewRGBA(image.Rect(0, 0, 40, 30))
			for i := 0; i < 60; i++ {
				switch rnd(8) {
				case 0:
					w.SetTitle("title")
				case 1:
					w.SetCursor(ptypes.Cursor(rnd(ptypes.NumCursors + 2)))
				case 2:
					w.Present(img, image.Rect(rnd(50)-5, rnd(40)-5, rnd(50), rnd(40)))
				case 3:
					w.Capture(image.Rect(0, 0, 1+rnd(8), 1+rnd(8)))
				case 4:
					w.clip.mu.Lock()
					w.clip.owned = false
					w.clip.mu.Unlock()
					w.ReadClipboard()
					w.WriteClipboard("hello")
				case 5:
					c.loadKeymap()
					c.xkbDetectableAutoRepeat()
				case 6:
					c.internAtoms([]string{"A", "B", "C"}, false)
					c.queryExtension("BIG-REQUESTS")
				case 7:
					c.getProperty(w.id, 39, false, 0, 0, 1<<20)
					c.sync()
				}
			}
			w.Close()
		}()
		select {
		case <-finished:
		case <-time.After(60 * time.Second):
			buf := make([]byte, 1<<16)
			t.Fatalf("seed %d: client stalled\n%s", seed, buf[:runtime.Stack(buf, true)])
		}
		select {
		case n := <-drained:
			t.Logf("seed %d: %d events decoded", seed, n)
		case <-time.After(10 * time.Second):
			t.Fatalf("seed %d: event channel never closed", seed)
		}
	}
}

// Truncating the stream at any point of a reply or event must end the
// connection cleanly.
func TestReviewTruncatedStreams(t *testing.T) {
	full := make([]byte, 0, 256)
	reply := make([]byte, 32+40)
	reply[0] = 1
	le.PutUint16(reply[2:], 1)
	le.PutUint32(reply[4:], 10)
	full = append(full, reply...)
	ge := make([]byte, 32+16)
	ge[0] = evGenericEvent
	le.PutUint32(ge[4:], 4)
	full = append(full, ge...)
	kr := make([]byte, 64) // KeyRelease + KeyPress pair (auto-repeat folding path)
	kr[0], kr[1] = evKeyRelease, 38
	kr[32], kr[33] = evKeyPress, 38
	full = append(full, kr...)
	for cut := 0; cut <= len(full); cut += 3 {
		c, err := fakeServer(t, func(srv net.Conn) {
			readReq(srv)
			srv.Write(full[:cut])
		})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.roundTrip(newReq(opGetInputFocus, 0, 0))
			for {
				if _, ok := c.nextEvent(); !ok {
					return
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("cut at %d: client did not notice the dead connection", cut)
		}
		if _, err := c.roundTrip(newReq(opGetInputFocus, 0, 0)); err == nil {
			t.Errorf("cut at %d: request on dead connection succeeded", cut)
		}
		c.close()
	}
}
