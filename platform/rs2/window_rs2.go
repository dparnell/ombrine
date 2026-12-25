//go:build rs2

package rs2

import (
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"browser/platform/internal/pixconv"
	"browser/platform/internal/ptypes"
)

// ErrClosed is returned when operating on a closed window.
var ErrClosed = errors.New("rs2: window closed")

var errTimeout = errors.New("rs2: window thread did not respond")

const (
	// callTimeout bounds synchronous calls into the window thread.
	callTimeout = 5 * time.Second
	maxSurface  = 16384
	maxFns      = 1 << 16
)

// Window is a Presentation Manager frame window whose client area shows
// the browser's picture. All methods are goroutine-safe.
type Window struct {
	hab           uintptr // the window thread's
	frame, client uintptr

	mu     sync.Mutex
	w, h   int
	scale  float64
	closed bool
	place  ptypes.Placement
	info   ptypes.ScreenInfo

	cursor atomic.Int32
	fsOn   atomic.Bool

	// The picture, BGRX from the bottom row up as PM has it.
	surfMu sync.Mutex
	surf   low
	sw, sh int
	valid  image.Rectangle // bounding box of what was presented

	fnMu   sync.Mutex
	fns    []func()
	posted bool
	ended  bool

	q          *evQueue
	events     chan ptypes.Event
	closing    chan struct{}
	threadDone chan struct{}
	fwdDone    chan struct{}

	// The window thread's.
	scratch   low // for the structures of PM calls
	inside    bool
	hidden    bool
	altGr     bool
	noPointer bool
	buttons   int
	lastPt    image.Point
	keys      map[uint32]string // what a key that is down gave, by scan code
	icon      uintptr
	before    swp // the frame before fullscreen
	opened    bool
}

// Offsets in scratch.
const (
	sMsg   = 0   // a QMSG
	sRect  = 64  // a RECTL
	sPos   = 128 // a SWP
	sPts   = 192 // four POINTLs
	sInfo  = 256 // a bitmapInfo
	sWord  = 384
	sTotal = 4096
)

// The windows by their client areas. While one is created (one at a time)
// its messages come before its handle is known.
var registry struct {
	sync.Mutex
	creating sync.Mutex
	byClient map[uintptr]*Window
	next     *Window
}

func lookup(hwnd uintptr) *Window {
	registry.Lock()
	defer registry.Unlock()
	w := registry.byClient[hwnd]
	if w == nil && registry.next != nil {
		w, registry.next = registry.next, nil
		w.client = hwnd
		registry.byClient[hwnd] = w
	}
	return w
}

// Open creates a window whose client area is w×h pels and starts its
// message loop on an OS thread of its own.
func Open(title string, w, h int) (*Window, error) {
	return OpenWith(title, w, h, ptypes.OpenOptions{})
}

// OpenWith is Open at a saved placement (platform.OpenWith).
func OpenWith(title string, w, h int, o ptypes.OpenOptions) (*Window, error) {
	if w <= 0 || h <= 0 || w > 32767 || h > 32767 {
		return nil, fmt.Errorf("rs2: bad window size %dx%d", w, h)
	}
	if err := winInitialize.Find(); err != nil {
		return nil, fmt.Errorf("rs2: no Presentation Manager: %w", err)
	}
	win := &Window{
		w: w, h: h, scale: 1,
		q:          newEvQueue(),
		events:     make(chan ptypes.Event, 256),
		closing:    make(chan struct{}),
		threadDone: make(chan struct{}),
		fwdDone:    make(chan struct{}),
		keys:       map[uint32]string{},
	}
	ready := make(chan error, 1)
	go win.thread(title, w, h, o, ready)
	if err := <-ready; err != nil {
		<-win.threadDone
		return nil, err
	}
	go func() {
		win.q.run(win.events, win.closing)
		close(win.fwdDone)
	}()
	return win, nil
}

var windowProc = sync.OnceValue(func() uintptr { return syscall.NewCallback(wndProc) })

func (w *Window) thread(title string, cw, ch int, o ptypes.OpenOptions, ready chan<- error) {
	// Never unlocked: the thread ends with this goroutine, and what PM
	// keeps for it too.
	runtime.LockOSThread()
	defer close(w.threadDone)
	defer w.endThread()

	w.scratch = newLow(sTotal)
	if w.scratch.p == 0 {
		ready <- errors.New("rs2: no memory below 4 GB")
		return
	}
	w.hab = uintptr(u32(winInitialize, 0))
	hmq := uintptr(u32(winCreateMsgQueue, w.hab, 0))
	if hmq == 0 {
		ready <- errors.New("rs2: this program has no Presentation Manager message queue")
		return
	}
	defer func() {
		winDestroyMsgQueue.Call(hmq)
		winTerminate.Call(w.hab)
	}()
	w.resizeSurface(cw, ch)
	class, text := lowText("Ombrine.Window"), lowText(title)
	defer class.free()
	defer text.free()
	winRegisterClass.Call(w.hab, class.p, windowProc(), csSizeRedraw|csMoveNotify, 0)
	*at[uint32](w.scratch.p, sWord) = fcfTitleBar | fcfSysMenu | fcfSizeBorder | fcfMinMax | fcfTaskList | fcfNoByteAl
	client := w.scratch.p + sWord + 8
	*at[uint32](client, 0) = 0
	registry.creating.Lock()
	registry.Lock()
	if registry.byClient == nil {
		registry.byClient = map[uintptr]*Window{}
	}
	registry.next = w
	count := len(registry.byClient)
	registry.Unlock()
	w.frame = uintptr(u32(winCreateStdWindow, hwndDesktop, 0, w.scratch.p+sWord, class.p, text.p, 0, 0, 0, client))
	registry.Lock()
	registry.next = nil
	registry.Unlock()
	registry.creating.Unlock()
	defer func() {
		registry.Lock()
		delete(registry.byClient, w.client)
		registry.Unlock()
	}()
	if w.frame == 0 || w.client == 0 {
		ready <- errors.New("rs2: WinCreateStdWindow failed")
		return
	}
	w.mu.Lock()
	w.scale = w.screenScale()
	w.mu.Unlock()
	w.setIcon(func(n int) []byte { return defaultIconPixels(n) })

	// The client area asked for, with its frame inside the work area.
	screen, work := w.screenRects()
	outer := w.frameFor(image.Rect(0, 0, cw, ch), screen)
	in := ptypes.Insets{Left: -outer.Min.X, Top: -outer.Min.Y, Right: outer.Max.X - cw, Bottom: outer.Max.Y - ch}
	r := image.Rect(o.X, o.Y, o.X+cw, o.Y+ch)
	if !o.HasPos {
		x := work.Min.X + max(0, (work.Dx()-outer.Dx())/2) + in.Left + count%8*24
		y := work.Min.Y + max(0, (work.Dy()-outer.Dy())/2) + in.Top + count%8*24
		r = image.Rect(x, y, x+cw, y+ch)
	}
	r = ptypes.FitRect(r, o.Display, []ptypes.Monitor{{Bounds: screen, Work: work, Primary: true}}, in)
	f := w.frameFor(r, screen)
	flags := uintptr(swpMove | swpSize | swpZOrder | swpShow | swpActivate)
	winSetWindowPos.Call(w.frame, hwndTop, signed(f.Min.X), signed(screen.Max.Y-f.Max.Y), signed(f.Dx()), signed(f.Dy()), flags)
	w.opened = true
	w.moved()
	if o.Maximized {
		winSetWindowPos.Call(w.frame, 0, 0, 0, 0, 0, swpMaximize)
	}
	winSetFocus.Call(hwndDesktop, w.client)
	ready <- nil

	msg := w.scratch.p + sMsg
	for u32(winGetMsg, w.hab, msg, 0, 0, 0) != 0 {
		winDispatchMsg.Call(w.hab, msg)
	}
	// (The end of the system or of the program from outside gets here
	// too, with the window still there.)
	winDestroyWindow.Call(w.frame)
}

func (w *Window) endThread() {
	w.fnMu.Lock()
	w.ended = true
	w.fns = nil // their callers see threadDone
	w.fnMu.Unlock()
	w.surfMu.Lock()
	w.surf.free()
	w.sw, w.sh = 0, 0
	w.surfMu.Unlock()
	if w.icon != 0 {
		winDestroyPointer.Call(w.icon)
	}
	w.scratch.free()
	w.q.end()
}

// do runs fn on the window thread, later (which the caller is not on: it
// only sends events). It reports false when the thread has ended.
func (w *Window) do(fn func()) bool {
	w.fnMu.Lock()
	if w.ended || len(w.fns) >= maxFns {
		w.fnMu.Unlock()
		return false
	}
	w.fns = append(w.fns, fn)
	post := !w.posted
	w.posted = true
	w.fnMu.Unlock()
	if post && u32(winPostMsg, w.client, wmRun, 0, 0) == 0 {
		w.fnMu.Lock()
		w.posted = false // the next do tries again
		w.fnMu.Unlock()
	}
	return true
}

// call runs fn on the window thread and waits for it.
func (w *Window) call(fn func()) error {
	done := make(chan struct{})
	if !w.do(func() { defer close(done); fn() }) {
		return ErrClosed
	}
	t := time.NewTimer(callTimeout)
	defer t.Stop()
	select {
	case <-done:
		return nil
	case <-w.threadDone:
		return ErrClosed
	case <-t.C:
		return errTimeout
	}
}

func (w *Window) runFns() {
	w.fnMu.Lock()
	fns := w.fns
	w.fns, w.posted = nil, false
	w.fnMu.Unlock()
	for _, fn := range fns {
		w.safe(fn)
	}
}

func (w *Window) safe(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "rs2: panic on the window thread:", r)
		}
	}()
	fn()
}

func (w *Window) emit(e ptypes.Event) { w.q.push(e) }

func defProc(hwnd, msg, mp1, mp2 uintptr) uintptr {
	r, _ := winDefWindowProc.Call(hwnd, msg, mp1, mp2)
	return r
}

func wndProc(hwnd, msg, mp1, mp2 uintptr) (ret uintptr) {
	hwnd, msg = uintptr(uint32(hwnd)), uintptr(uint32(msg))
	w := lookup(hwnd)
	if w == nil {
		return defProc(hwnd, msg, mp1, mp2)
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "rs2: panic in the window procedure:", r)
			ret = defProc(hwnd, msg, mp1, mp2)
		}
	}()
	return w.handle(hwnd, msg, mp1, mp2)
}

func (w *Window) handle(hwnd, msg, mp1, mp2 uintptr) uintptr {
	switch {
	case msg == wmMouseMove || msg >= wmButton1Down && msg <= wmButton3DblClk:
		return w.onMouse(msg, mp1, mp2)
	}
	switch msg {
	case wmRun:
		w.runFns()
		return 0
	case wmClose:
		w.emit(ptypes.CloseEvent{})
		return 0
	case wmEraseBkgnd:
		return 0
	case wmPaint:
		w.onPaint()
		return 0
	case wmSize:
		w.onSize(int(int16(low16(mp2))), int(int16(high16(mp2))))
		return 0
	case wmMove:
		w.moved()
		return 0
	case wmSetFocus:
		on := low16(mp2) != 0
		if !on {
			w.altGr = false
			clear(w.keys)
		}
		w.emit(ptypes.FocusEvent{Focused: on})
		return 0
	case wmMouseLeave:
		w.leave()
		return 0
	case wmContextMenu: // (what PM makes of a click; the ui makes its own)
		return 1
	case wmRs2Wheel, wmRs2HWheel:
		return w.onWheel(msg, mp1, mp2)
	case wmChar:
		w.onKey(mp1, mp2)
		return 1
	case wmTranslateAccel:
		if w.keepKey(mp1) {
			return 0
		}
	}
	return defProc(hwnd, msg, mp1, mp2)
}

// --- The picture ---

func (w *Window) resizeSurface(nw, nh int) {
	nw, nh = max(1, min(nw, maxSurface)), max(1, min(nh, maxSurface))
	w.surfMu.Lock()
	defer w.surfMu.Unlock()
	if nw == w.sw && nh == w.sh && w.surf.p != 0 {
		return
	}
	n := newLow(nw * nh * 4)
	if n.p == 0 {
		return // the old one stays, Present clips to it
	}
	b := n.bytes()
	for i := range b {
		b[i] = 0xff
	}
	if w.surf.p != 0 {
		old := w.surf.bytes()
		cw := min(nw, w.sw) * 4
		for y := range min(nh, w.sh) { // from the top
			copy(b[(nh-1-y)*nw*4:][:cw], old[(w.sh-1-y)*w.sw*4:])
		}
		w.surf.free()
	}
	w.surf, w.sw, w.sh = n, nw, nh
	w.valid = w.valid.Intersect(image.Rect(0, 0, nw, nh))
}

// draw shows the part r of the picture (window thread).
func (w *Window) draw(hps uintptr, r image.Rectangle) {
	w.surfMu.Lock()
	defer w.surfMu.Unlock()
	r = r.Intersect(image.Rect(0, 0, w.sw, w.sh))
	if r.Empty() {
		return
	}
	_, h := w.Size()
	*at[bitmapInfo](w.scratch.p, sInfo) = newBitmapInfo(w.sw, w.sh, 32)
	// The target's corners are inside it, the source's top right is not.
	*at[[4]pointl](w.scratch.p, sPts) = [4]pointl{
		{int32(r.Min.X), int32(h - r.Max.Y)}, {int32(r.Max.X - 1), int32(h - r.Min.Y - 1)},
		{int32(r.Min.X), int32(w.sh - r.Max.Y)}, {int32(r.Max.X), int32(w.sh - r.Min.Y)},
	}
	const ropSrcCopy, bboIgnore = 0xcc, 2
	gpiDrawBits.Call(hps, w.surf.p, w.scratch.p+sInfo, 4, w.scratch.p+sPts, ropSrcCopy, bboIgnore)
}

func (w *Window) onPaint() {
	rc := at[rectl](w.scratch.p, sRect)
	hps := uintptr(u32(winBeginPaint, w.client, 0, w.scratch.p+sRect))
	if hps == 0 {
		return
	}
	_, h := w.Size()
	r := image.Rect(int(rc.XLeft), h-int(rc.YTop), int(rc.XRight), h-int(rc.YBottom))
	w.draw(hps, r)
	winEndPaint.Call(hps)
	w.surfMu.Lock()
	expose := !r.Empty() && !r.In(w.valid)
	w.surfMu.Unlock()
	if expose {
		w.emit(ptypes.ExposeEvent{Rect: r})
	}
}

// Present copies the dirty part of img to the window and returns when it
// is on the screen.
func (w *Window) Present(img *image.RGBA, dirty image.Rectangle) error {
	if img == nil {
		return errors.New("rs2: nil image")
	}
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return ErrClosed
	}
	w.surfMu.Lock()
	r := dirty.Intersect(img.Rect).Intersect(image.Rect(0, 0, w.sw, w.sh))
	if !r.Empty() && w.surf.p != 0 {
		b := w.surf.bytes()
		dx := r.Dx() * 4
		for y := r.Min.Y; y < r.Max.Y; y++ {
			o := ((w.sh-1-y)*w.sw + r.Min.X) * 4
			s := img.PixOffset(r.Min.X, y)
			pixconv.RGBAToBGRX(b[o:o+dx], img.Pix[s:s+dx])
		}
		w.valid = w.valid.Union(r)
	}
	w.surfMu.Unlock()
	if r.Empty() {
		return nil
	}
	return w.call(func() {
		if hps := uintptr(u32(winGetPS, w.client)); hps != 0 {
			w.draw(hps, r)
			winReleasePS.Call(hps)
		}
	})
}

// --- Size and place ---

func (w *Window) query(hwnd uintptr) swp {
	p := at[swp](w.scratch.p, sPos)
	*p = swp{}
	winQueryWindowPos.Call(hwnd, w.scratch.p+sPos)
	return *p
}

func (w *Window) style() uint32 { return u32(winQueryWindowULong, w.frame, signed(qwlStyle)) }

func (w *Window) onSize(nw, nh int) {
	if hidden := w.style()&wsMinimized != 0; hidden != w.hidden {
		w.hidden = hidden
		w.emit(ptypes.WindowStateEvent{Hidden: hidden})
	}
	if w.hidden || nw <= 0 || nh <= 0 {
		w.moved()
		return
	}
	w.resizeSurface(nw, nh)
	w.mu.Lock()
	changed := nw != w.w || nh != w.h
	w.w, w.h = nw, nh
	w.mu.Unlock()
	w.moved()
	if changed {
		w.emit(ptypes.ResizeEvent{W: nw, H: nh})
	}
}

// screenRects are the screen and what the WarpCenter leaves of it.
func (w *Window) screenRects() (screen, work image.Rectangle) {
	p := w.scratch.p + sRect
	rc := at[rectl](p, 0)
	*rc = rectl{}
	winQueryWindowRect.Call(hwndDesktop, p)
	h := rc.YTop
	screen = image.Rect(0, 0, int(rc.XRight), int(h))
	work = screen
	*rc = rectl{}
	if winQueryWorkArea.Find() == nil && u32(winQueryWorkArea, hwndDesktop, p) != 0 {
		r := image.Rect(int(rc.XLeft), int(h-rc.YTop), int(rc.XRight), int(h-rc.YBottom)).Intersect(screen)
		if !r.Empty() {
			work = r
		}
	}
	return
}

// frameFor is the frame around the client area r (from the screen's top).
func (w *Window) frameFor(r, screen image.Rectangle) image.Rectangle {
	h := screen.Max.Y
	p := w.scratch.p + sRect
	rc := at[rectl](p, 0)
	*rc = rectl{int32(r.Min.X), int32(h - r.Max.Y), int32(r.Max.X), int32(h - r.Min.Y)}
	winCalcFrameRect.Call(w.frame, p, 0)
	return image.Rect(int(rc.XLeft), h-int(rc.YTop), int(rc.XRight), h-int(rc.YBottom))
}

// moved notes where the window is, for ScreenInfo and Placement.
func (w *Window) moved() {
	if !w.opened {
		return
	}
	screen, work := w.screenRects()
	style := w.style()
	f := w.query(w.frame)
	h := screen.Max.Y
	frame := image.Rect(int(f.X), h-int(f.Y+f.Cy), int(f.X+f.Cx), h-int(f.Y))
	w.mu.Lock()
	w.info = ptypes.ScreenInfo{Monitor: screen, Work: work, Frame: frame}
	p := &w.place
	p.Display = screen
	p.Minimized = style&wsMinimized != 0
	p.Fullscreen = w.fsOn.Load()
	if !p.Minimized && !p.Fullscreen {
		p.Maximized = style&wsMaximized != 0
		if !p.Maximized {
			c := at[[2]pointl](w.scratch.p, sPts)
			*c = [2]pointl{{0, int32(w.h)}}
			winMapWindowPoints.Call(w.client, hwndDesktop, w.scratch.p+sPts, 1)
			p.W, p.H = w.w, w.h
			p.X, p.Y, p.HasPos = int(c[0].X), h-int(c[0].Y), true
		}
	}
	w.mu.Unlock()
	w.emit(ptypes.ScreenEvent{})
}

// ScreenInfo implements platform.ScreenInfoer.
func (w *Window) ScreenInfo() (ptypes.ScreenInfo, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.info, !w.info.Monitor.Empty()
}

// Placement implements platform.Placer.
func (w *Window) Placement() (ptypes.Placement, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.place, !w.closed && w.place.W > 0
}

// screenScale is the display's font resolution, 96 dpi being 1 (rs2's
// RS2SCALE), or $BROWSER_SCALE.
func (w *Window) screenScale() float64 {
	if v, err := strconv.ParseFloat(os.Getenv("BROWSER_SCALE"), 64); err == nil && v >= 0.25 && v <= 8 {
		return v
	}
	hps := uintptr(u32(winGetPS, w.client))
	if hps == 0 {
		return 1
	}
	defer winReleasePS.Call(hps)
	const capsHorizontalFontRes = 36
	p := w.scratch.p + sWord
	*at[uint32](p, 0) = 0
	devQueryCaps.Call(uintptr(u32(gpiQueryDevice, hps)), capsHorizontalFontRes, 1, p)
	if dpi := *at[uint32](p, 0); dpi >= 96 && dpi <= 960 {
		return float64(dpi) / 96
	}
	return 1
}

// ScaleFactor implements platform.Scaler.
func (w *Window) ScaleFactor() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.scale
}

// Size returns the client area's size.
func (w *Window) Size() (int, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w, w.h
}

// IsFullscreen reports whether the window covers the screen.
func (w *Window) IsFullscreen() bool { return w.fsOn.Load() }

// SetFullscreen implements platform.Fullscreener: the client area covers
// the screen, with the frame around it outside.
func (w *Window) SetFullscreen(on bool) error {
	return w.call(func() {
		if on == w.fsOn.Load() {
			return
		}
		if !on {
			b := w.before
			w.fsOn.Store(false)
			winSetWindowPos.Call(w.frame, hwndTop, signed(int(b.X)), signed(int(b.Y)), signed(int(b.Cx)), signed(int(b.Cy)), swpMove|swpSize)
			w.moved()
			return
		}
		w.before = w.query(w.frame)
		w.fsOn.Store(true)
		screen, _ := w.screenRects()
		f := w.frameFor(screen, screen)
		winSetWindowPos.Call(w.frame, hwndTop, signed(f.Min.X), signed(screen.Max.Y-f.Max.Y), signed(f.Dx()), signed(f.Dy()),
			swpMove|swpSize|swpZOrder|swpActivate)
	})
}

// Raise implements platform.Raiser.
func (w *Window) Raise() {
	w.do(func() {
		if w.style()&wsMinimized != 0 {
			winSetWindowPos.Call(w.frame, 0, 0, 0, 0, 0, swpRestore)
		}
		winSetWindowPos.Call(w.frame, hwndTop, 0, 0, 0, 0, swpZOrder|swpShow|swpActivate)
	})
}

// SetTitle sets the window's title (in the task list too).
func (w *Window) SetTitle(title string) {
	r := []rune(title)
	if len(r) > 250 {
		r = r[:250]
	}
	w.do(func() {
		t := lowText(string(r))
		winSetWindowText.Call(w.frame, t.p)
		t.free()
	})
}

// Events returns the event stream (closed after Close, or when the
// window is gone).
func (w *Window) Events() <-chan ptypes.Event { return w.events }

// Close destroys the window, ends its thread and closes Events.
func (w *Window) Close() error {
	w.mu.Lock()
	was := w.closed
	w.closed = true
	w.mu.Unlock()
	if was {
		<-w.fwdDone
		return nil
	}
	w.do(func() { winPostMsg.Call(w.client, wmQuit, 0, 0) })
	t := time.NewTimer(callTimeout)
	select {
	case <-w.threadDone:
	case <-t.C:
	}
	t.Stop()
	close(w.closing)
	<-w.fwdDone
	return nil
}

// --- The icon ---

// SetIcon implements platform.Iconer.
func (w *Window) SetIcon(img image.Image) error {
	if img == nil || img.Bounds().Empty() || img.Bounds().Dx() > 4096 || img.Bounds().Dy() > 4096 {
		return errors.New("rs2: bad icon")
	}
	var err error
	if e := w.call(func() { err = w.setIcon(func(n int) []byte { return iconPixels(img, n) }) }); e != nil {
		return e
	}
	return err
}

func (w *Window) setIcon(pix func(n int) []byte) error {
	const n, cbmInit = 64, 4
	src := pix(n) // BGRA from the top
	hps := uintptr(u32(winGetPS, w.client))
	if hps == 0 {
		return errors.New("rs2: no presentation space")
	}
	defer winReleasePS.Call(hps)
	m := newLow(infoHeaderSize*2 + 64 + n*n*4)
	if m.p == 0 {
		return errors.New("rs2: no memory below 4 GB")
	}
	defer m.free()
	const bitsAt = 192
	b := m.bytes()[bitsAt:]
	bitmap := func(h, bits int) uintptr {
		i := newBitmapInfo(n, h, bits)
		i.Colors = [2]uint32{0, 0xffffff}
		*at[bitmapInfo](m.p, 0) = i
		return uintptr(u32(gpiCreateBitmap, hps, m.p, cbmInit, m.p+bitsAt, m.p))
	}
	for y := range n {
		copy(b[(n-1-y)*n*4:][:n*4], src[y*n*4:])
	}
	// (A pel that shows nothing has no colour either.)
	for i := range n * n {
		if b[i*4+3] < 128 {
			clear(b[i*4 : i*4+3])
		}
	}
	colour := bitmap(n, 32)
	clear(b)
	// One bit a pel: the XOR mask, and above it the AND mask.
	for y := range n {
		for x := range n {
			if src[(y*n+x)*4+3] < 128 {
				b[(2*n-1-y)*(n/8)+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	mask := bitmap(2*n, 1)
	*at[[7]uint32](m.p, 0) = [7]uint32{0, 0, 0, uint32(mask), uint32(colour), 0, 0}
	icon := uintptr(u32(winCreatePointer, hwndDesktop, m.p))
	gpiDeleteBitmap.Call(mask)
	gpiDeleteBitmap.Call(colour)
	if icon == 0 {
		return errors.New("rs2: WinCreatePointerIndirect failed")
	}
	winSendMsg.Call(w.frame, wmSetIcon, icon, 0)
	if w.icon != 0 {
		winDestroyPointer.Call(w.icon)
	}
	w.icon = icon
	return nil
}
