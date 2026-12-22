//go:build linux

package wayland

import (
	"math/rand"
	"os"
	"syscall"
	"testing"
	"time"

	"browser/platform/internal/ptypes"
)

// waitClosed waits for the window's event channel to close (the
// connection was dropped) and reports whether it did.
func waitClosed(win *Window, d time.Duration) bool {
	deadline := time.After(d)
	for {
		select {
		case _, ok := <-win.Events():
			if !ok {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func countFDs(t *testing.T) int {
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc/self/fd")
	}
	return len(ents)
}

func raw(obj uint32, op uint16, body []byte) []byte {
	m := newMsg(obj, op)
	m.b = append(m.b, body...)
	m.pad()
	b, _ := m.finish()
	return b
}

func TestHostileCompositor(t *testing.T) {
	cases := []struct {
		name  string
		fatal bool
		send  func(s *fakeServer, w *Window)
	}{
		{"short size", true, func(s *fakeServer, w *Window) { s.sendRaw([]byte{1, 0, 0, 0, 0, 0, 4, 0}) }},
		{"huge size", true, func(s *fakeServer, w *Window) { s.sendRaw([]byte{1, 0, 0, 0, 0, 0, 0xff, 0xff}) }},
		{"bad opcode", true, func(s *fakeServer, w *Window) { s.sendRaw(raw(1, 9, nil)) }},
		{"protocol error", true, func(s *fakeServer, w *Window) {
			s.send(newMsg(1, 0).u32(1).u32(3).str("bad things \x1b[31m happened"))
		}},
		{"string without NUL", true, func(s *fakeServer, w *Window) {
			s.sendRaw(raw(s.tl(), 0, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0, 0}))
		}},
		{"truncated args", true, func(s *fakeServer, w *Window) { s.sendRaw(raw(s.xs(), 0, nil)) }},
		{"keymap without fd", true, func(s *fakeServer, w *Window) {
			s.send(newMsg(s.object("wl_keyboard"), 0).u32(1).u32(100))
		}},
		{"keymap pipe fd", false, func(s *fakeServer, w *Window) {
			var p [2]int
			syscall.Pipe2(p[:], syscall.O_CLOEXEC)
			s.send(newMsg(s.object("wl_keyboard"), 0).u32(1).fd(p[0]).u32(100))
			syscall.Close(p[0])
			syscall.Close(p[1])
		}},
		{"keymap lying size", false, func(s *fakeServer, w *Window) {
			fd := memfdWith(t, []byte("xkb_keymap {"))
			s.send(newMsg(s.object("wl_keyboard"), 0).u32(1).fd(fd).u32(1 << 20))
			syscall.Close(fd)
		}},
		{"keymap too large", false, func(s *fakeServer, w *Window) {
			fd := memfdWith(t, []byte("x"))
			s.send(newMsg(s.object("wl_keyboard"), 0).u32(1).fd(fd).u32(0xffffffff))
			syscall.Close(fd)
		}},
		{"keymap garbage", false, func(s *fakeServer, w *Window) {
			junk := make([]byte, 5000)
			rand.New(rand.NewSource(1)).Read(junk)
			fd := memfdWith(t, junk)
			s.send(newMsg(s.object("wl_keyboard"), 0).u32(1).fd(fd).u32(5000))
			syscall.Close(fd)
			kb := s.object("wl_keyboard")
			s.send(newMsg(kb, 3).u32(1).u32(0).u32(30).u32(1))
			s.send(newMsg(kb, 3).u32(1).u32(0).u32(0xffffffff).u32(1))
		}},
		{"unknown object", false, func(s *fakeServer, w *Window) { s.sendRaw(raw(12345, 0, []byte{1, 2, 3, 4})) }},
		{"offer with client id", true, func(s *fakeServer, w *Window) {
			s.send(newMsg(s.object("wl_data_device"), 0).u32(77))
		}},
		{"offer reusing id", true, func(s *fakeServer, w *Window) {
			dev := s.object("wl_data_device")
			s.send(newMsg(dev, 0).u32(serverIDBase + 5))
			s.send(newMsg(dev, 0).u32(serverIDBase + 5))
		}},
		{"selection unknown offer", false, func(s *fakeServer, w *Window) {
			s.send(newMsg(s.object("wl_data_device"), 5).u32(serverIDBase + 999))
		}},
		{"source send bogus mime", false, func(s *fakeServer, w *Window) {
			w.WriteClipboard("x")
			time.Sleep(20 * time.Millisecond)
			src := s.object("wl_data_source")
			var p [2]int
			syscall.Pipe2(p[:], syscall.O_CLOEXEC)
			s.send(newMsg(src, 1).str("image/png").fd(p[1]))
			syscall.Close(p[1])
			syscall.Close(p[0])
		}},
		{"many offers and mimes", false, func(s *fakeServer, w *Window) {
			dev := s.object("wl_data_device")
			for i := 0; i < 100; i++ {
				id := s.newServerObject("wl_data_offer")
				s.send(newMsg(dev, 0).u32(id))
				for j := 0; j < 100; j++ {
					s.send(newMsg(id, 0).str("text/plain"))
				}
			}
		}},
		{"absurd values", false, func(s *fakeServer, w *Window) {
			ptr, kb, out := s.object("wl_pointer"), s.object("wl_keyboard"), s.object("wl_output")
			s.send(newMsg(out, 3).i32(-5))
			s.send(newMsg(out, 3).i32(1 << 30))
			s.send(newMsg(s.surf(), 2).i32(0))
			s.send(newMsg(s.surf(), 0).u32(999))
			s.send(newMsg(ptr, 0).u32(1).u32(s.surf()).i32(-1 << 31).i32(1<<31 - 1))
			s.send(newMsg(ptr, 9).u32(0).i32(-1 << 31))
			s.send(newMsg(ptr, 8).u32(0).i32(1<<31 - 1))
			s.send(newMsg(ptr, 5))
			s.send(newMsg(kb, 5).i32(-1).i32(-1))
			s.send(newMsg(kb, 5).i32(1 << 30).i32(1 << 30))
			s.send(newMsg(s.tl(), 0).i32(-100).i32(-100).array([]byte{1, 2, 3}))
			s.send(newMsg(s.xs(), 0).u32(9))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newFakeServer(t, nil)
			win := openFake(t, s, 30, 30)
			tc.send(s, win)
			closed := waitClosed(win, 300*time.Millisecond)
			if closed != tc.fatal {
				t.Fatalf("connection closed=%v, want %v", closed, tc.fatal)
			}
			if !closed {
				// Still usable.
				p := pattern(30, 30)
				if err := win.Present(p, p.Rect); err != nil {
					t.Fatal(err)
				}
				win.SetCursor(ptypes.CursorText)
			}
		})
	}
}

func TestHostileFDFlood(t *testing.T) {
	before := countFDs(t)
	func() {
		s := newFakeServer(t, nil)
		win := openFake(t, s, 30, 30)
		// fds attached to messages for unknown objects pile up until the
		// queue limit closes the connection.
		for i := 0; i < 20 && !win.c.isClosed(); i++ {
			fds := make([]int, 20)
			for j := range fds {
				fds[j] = memfdWith(t, []byte("x"))
			}
			s.sendRaw(raw(54321, 0, nil), fds...)
			for _, fd := range fds {
				syscall.Close(fd)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !waitClosed(win, 2*time.Second) {
			t.Fatal("fd flood did not close the connection")
		}
		win.Close()
		s.close()
	}()
	time.Sleep(50 * time.Millisecond)
	if after := countFDs(t); after > before+2 {
		t.Fatalf("fd leak: %d before, %d after", before, after)
	}
}

// TestHostileRandom sends random messages to the client's objects.
func TestHostileRandom(t *testing.T) {
	n := 60
	if testing.Short() {
		n = 10
	}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < n; i++ {
		s := newFakeServer(t, nil)
		win := openFake(t, s, 20, 20)
		s.mu.Lock()
		var ids []uint32
		for id := range s.objs {
			ids = append(ids, id)
		}
		s.mu.Unlock()
		for j := 0; j < 30; j++ {
			body := make([]byte, rng.Intn(40))
			rng.Read(body)
			// Bias some words towards small values (lengths, ids).
			for k := 0; k+4 <= len(body); k += 4 {
				if rng.Intn(2) == 0 {
					ne.PutUint32(body[k:], uint32(rng.Intn(16)))
				}
			}
			s.sendRaw(raw(ids[rng.Intn(len(ids))], uint16(rng.Intn(12)), body))
		}
		waitClosed(win, 20*time.Millisecond)
		win.Close()
		s.close()
	}
}
