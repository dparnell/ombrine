// Package ui is the browser chrome: tabs, toolbar (back/forward/reload),
// an editable address bar, a loading indicator and a status bubble, drawn
// with gfx + gfx/text around engine pages in a platform window.
package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"browser/engine"
	"browser/gfx"
	"browser/gfx/text"
	"browser/internal/geom"
	"browser/netload"
	"browser/platform"
)

// Config configures the GUI browser.
type Config struct {
	Width, Height int     // initial window size (px)
	DPR           float64 // initial page zoom
	Scripting     bool
	SearchURL     string // "internal" (default, about:search), "ddg", or a search URL prefix
	// Resolver checks ambiguous address-bar input (default net.DefaultResolver).
	Resolver   HostResolver
	Home       string // initial URL ("" = about:blank)
	Quiet      bool   // do not print console messages
	ForcedDark bool   // forced dark reading mode (toggled with Ctrl+Shift+D)

	// Window, if set, is used instead of opening a platform window
	// (tests). Run closes it on exit.
	Window platform.Window
}

// Chrome geometry in UI px.
const (
	tabH    = 30.0
	toolH   = 40.0
	chromeH = tabH + toolH
	btnW    = 32.0
	tabMaxW = 220.0
	tabMinW = 60.0
	statusH = 22.0
	maxTabs = 32
)

type tab struct {
	page      *engine.Page
	mu        sync.Mutex
	img       *image.RGBA // last frame (device px of page area)
	title     string
	url       string
	loading   bool
	back      bool
	fwd       bool
	status    string
	cursor    platform.Cursor
	zoom      float64
	typed     string // address-bar text being edited for this tab
	editing   bool
	loadStart time.Time
}

// Browser is the running GUI.
type Browser struct {
	cfg    Config
	win    platform.Window
	clip   platform.Clipboard
	loader *netload.Loader
	fonts  *text.FontDB
	face   text.Face

	tabs   []*tab
	active int

	ui      chan func()
	wake    chan struct{}
	quit    bool
	w, h    int
	buf     *image.RGBA
	dirtyCh bool            // chrome needs repaint
	dirtyPg bool            // page area needs repaint
	pgRect  image.Rectangle // part of the page frame that changed (page coordinates)

	// address bar
	addrFocus  bool
	addr       []rune
	caret      int
	anchor     int
	blinkStart time.Time

	mouseX, mouseY int
	inPage         bool
	hoverBtn       string
	pressBtn       string
	cursor         platform.Cursor
	lastTitle      string
	navSeq         uint64 // bumped to drop a pending ambiguous-input DNS check
}

// Run opens the window and runs the browser until it is closed.
func Run(cfg Config) error {
	if cfg.Width <= 0 {
		cfg.Width = 1280
	}
	if cfg.Height <= 0 {
		cfg.Height = 800
	}
	if cfg.DPR <= 0 {
		cfg.DPR = 1
	}
	win := cfg.Window
	if win == nil {
		var err error
		win, err = platform.Open("Browser", cfg.Width, cfg.Height+int(chromeH))
		if err != nil {
			return err
		}
	}
	b := &Browser{
		cfg:    cfg,
		win:    win,
		loader: netload.NewLoader(),
		fonts:  text.NewFontDB(),
		ui:     make(chan func(), 4096),
		wake:   make(chan struct{}, 1),
	}
	if c, ok := win.(platform.Clipboard); ok {
		b.clip = c
	}
	b.face = b.fonts.Match([]string{"sans-serif"}, 400, text.StyleNormal, 100)
	b.w, b.h = win.Size()
	b.newTab(cfg.Home)
	if cfg.Home == "" {
		b.focusAddress()
	}
	b.loop()
	for _, t := range b.tabs {
		t.page.Close()
	}
	return win.Close()
}

// post runs fn on the UI goroutine (goroutine-safe).
func (b *Browser) post(fn func()) {
	select {
	case b.ui <- fn:
	default:
		// UI is saturated: drop non-essential updates
	}
}

func (b *Browser) cur() *tab {
	if b.active < 0 || b.active >= len(b.tabs) {
		return nil
	}
	return b.tabs[b.active]
}

func (b *Browser) pageSize() (int, int) {
	h := b.h - int(chromeH)
	if h < 1 {
		h = 1
	}
	return max(b.w, 1), h
}

func (b *Browser) newTab(u string) *tab {
	if len(b.tabs) >= maxTabs {
		return nil
	}
	t := &tab{zoom: b.cfg.DPR, title: "New Tab"}
	pw, ph := b.pageSize()
	t.page = engine.NewPage(engine.Config{
		Width: pw, Height: ph, DPR: t.zoom,
		Loader: b.loader, Fonts: b.fonts, ScriptingEnabled: b.cfg.Scripting, Clipboard: b.clip,
		ForcedDark: b.cfg.ForcedDark,
		OnFrame: func(img *image.RGBA, dirty image.Rectangle) {
			t.mu.Lock()
			if t.img == nil || t.img.Rect != img.Rect {
				t.img = image.NewRGBA(img.Rect)
				dirty = img.Rect
			}
			// only the changed region (the engine reports what differs
			// from the previous frame)
			dirty = dirty.Intersect(img.Rect)
			for y := dirty.Min.Y; y < dirty.Max.Y; y++ {
				o := img.PixOffset(dirty.Min.X, y)
				copy(t.img.Pix[o:o+4*dirty.Dx()], img.Pix[o:o+4*dirty.Dx()])
			}
			t.mu.Unlock()
			b.post(func() {
				if b.cur() == t {
					b.pgRect = b.pgRect.Union(dirty)
				}
			})
		},
		OnTitle: func(s string) { b.post(func() { t.title = s; b.dirtyCh = true }) },
		OnURL: func(s string) {
			b.post(func() {
				t.url = s
				if b.cur() == t && !b.addrFocus {
					b.addr = []rune(displayURL(s))
				}
				b.dirtyCh = true
			})
		},
		OnLoading: func(l bool) {
			b.post(func() {
				t.loading = l
				if l {
					t.loadStart = time.Now()
				}
				b.dirtyCh = true
			})
		},
		OnHistory: func(bk, fw bool) { b.post(func() { t.back, t.fwd = bk, fw; b.dirtyCh = true }) },
		OnStatus:  func(s string) { b.post(func() { t.status = s; b.dirtyPg = true }) },
		OnCursor:  func(c platform.Cursor) { b.post(func() { t.cursor = c; b.updateCursor() }) },
		OnOpenTab: func(u string) { b.post(func() { b.newTab(u) }) },
		OnConsole: func(level, msg string) {
			if !b.cfg.Quiet {
				fmt.Fprintf(os.Stderr, "console.%s: %s\n", level, msg)
			}
		},
		OnDialog: func(kind, msg, def string) (string, bool) {
			fmt.Fprintf(os.Stderr, "[%s] %s\n", kind, msg)
			return def, true
		},
	})
	b.tabs = append(b.tabs, t)
	b.switchTab(len(b.tabs) - 1)
	if u != "" {
		b.navigateInput(t, u)
	}
	return t
}

func (b *Browser) closeTab(i int) {
	if i < 0 || i >= len(b.tabs) {
		return
	}
	t := b.tabs[i]
	go t.page.Close()
	b.tabs = append(b.tabs[:i], b.tabs[i+1:]...)
	if len(b.tabs) == 0 {
		b.quit = true
		return
	}
	if b.active >= len(b.tabs) {
		b.active = len(b.tabs) - 1
	}
	b.switchTab(b.active)
}

func (b *Browser) switchTab(i int) {
	if i < 0 || i >= len(b.tabs) {
		return
	}
	b.navSeq++
	if old := b.cur(); old != nil && b.addrFocus {
		old.typed, old.editing = string(b.addr), true
	}
	b.active = i
	t := b.tabs[i]
	if t.editing {
		b.addr = []rune(t.typed)
	} else {
		b.addr = []rune(displayURL(t.url))
		b.addrFocus = false
	}
	pw, ph := b.pageSize()
	t.page.SendInput(platform.ResizeEvent{W: pw, H: ph})
	b.dirtyCh, b.dirtyPg = true, true
	b.updateCursor()
}

func displayURL(s string) string {
	if s == "about:blank" {
		return ""
	}
	return s
}

// navigateInput navigates t to address-bar input. Ambiguous input (a
// single word, an unknown suffix) is resolved by a short DNS lookup on a
// goroutine; the result is dropped if the user edits the address, switches
// tabs or types again meanwhile.
func (b *Browser) navigateInput(t *tab, text string) {
	b.navSeq++
	c := ClassifyInput(text)
	if c.Kind != InputAmbiguous {
		u := c.URL
		if c.Kind == InputSearch {
			u = SearchFor(c.Text, b.cfg.SearchURL)
		}
		if b.cur() == t {
			b.addr = []rune(displayURL(u))
		}
		t.page.Navigate(u)
		return
	}
	seq := b.navSeq
	if b.cur() == t {
		b.addr = []rune(c.Text)
	}
	resolver := b.cfg.Resolver
	go func() {
		ok := HostResolves(context.Background(), resolver, c.Host, ambiguousLookupTimeout)
		b.post(func() {
			if b.navSeq != seq || !b.hasTab(t) {
				return
			}
			u := c.URL
			if !ok {
				u = SearchFor(c.Text, b.cfg.SearchURL)
			}
			if b.cur() == t && !b.addrFocus {
				b.addr = []rune(displayURL(u))
				b.dirtyCh = true
			}
			t.page.Navigate(u)
		})
	}()
}

func (b *Browser) hasTab(t *tab) bool {
	for _, x := range b.tabs {
		if x == t {
			return true
		}
	}
	return false
}

func (b *Browser) focusAddress() {
	b.navSeq++
	b.addrFocus = true
	b.anchor, b.caret = 0, len(b.addr)
	b.blinkStart = time.Now()
	b.dirtyCh = true
}

func (b *Browser) updateCursor() {
	c := platform.CursorDefault
	if b.inPage {
		if t := b.cur(); t != nil {
			c = t.cursor
		}
	} else if b.mouseY >= int(tabH) && b.inAddressBar(b.mouseX, b.mouseY) {
		c = platform.CursorText
	}
	if c != b.cursor {
		b.cursor = c
		b.win.SetCursor(c)
	}
}

// loop is the UI event loop.
func (b *Browser) loop() {
	events := b.win.Events()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	b.render()
	for !b.quit {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			b.handle(ev)
		case fn := <-b.ui:
			fn()
		case <-ticker.C:
			if t := b.cur(); t != nil && t.loading {
				b.dirtyCh = true
			}
			if b.addrFocus {
				b.dirtyCh = true
			}
		}
		// drain queued work before painting
		for drained := false; !drained && !b.quit; {
			select {
			case fn := <-b.ui:
				fn()
			case ev, ok := <-events:
				if !ok {
					return
				}
				b.handle(ev)
			default:
				drained = true
			}
		}
		if b.dirtyCh || b.dirtyPg || !b.pgRect.Empty() {
			b.render()
		}
	}
}

func (b *Browser) handle(ev platform.Event) {
	switch e := ev.(type) {
	case platform.CloseEvent:
		b.quit = true
	case platform.ResizeEvent:
		if e.W > 0 && e.H > 0 {
			b.w, b.h = e.W, e.H
			pw, ph := b.pageSize()
			if t := b.cur(); t != nil {
				t.page.SendInput(platform.ResizeEvent{W: pw, H: ph})
			}
			b.dirtyCh, b.dirtyPg = true, true
		}
	case platform.ExposeEvent:
		b.dirtyCh, b.dirtyPg = true, true
	case platform.FocusEvent:
		if t := b.cur(); t != nil {
			t.page.SendInput(e)
		}
	case platform.MouseEvent:
		b.handleMouse(e)
	case platform.WheelEvent:
		if e.Mods.Ctrl() {
			if e.DY < 0 {
				b.zoom(1)
			} else if e.DY > 0 {
				b.zoom(-1)
			}
			return
		}
		if float64(e.Y) >= chromeH {
			if t := b.cur(); t != nil {
				e.Y -= int(chromeH)
				t.page.SendInput(e)
			}
		}
	case platform.KeyEvent:
		b.handleKey(e)
	}
}

// toggleDark switches the forced dark reading mode of every tab (and of
// tabs opened later).
func (b *Browser) toggleDark() {
	b.cfg.ForcedDark = !b.cfg.ForcedDark
	for _, t := range b.tabs {
		t.page.SetForcedDark(b.cfg.ForcedDark)
	}
}

func (b *Browser) zoom(dir int) {
	t := b.cur()
	if t == nil {
		return
	}
	steps := []float64{0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3}
	i := 0
	for j, s := range steps {
		if math.Abs(s-t.zoom) < math.Abs(steps[i]-t.zoom) {
			i = j
		}
	}
	switch {
	case dir > 0 && i < len(steps)-1:
		i++
	case dir < 0 && i > 0:
		i--
	case dir == 0:
		i = 5
	}
	t.zoom = steps[i]
	t.page.SetZoom(t.zoom)
	b.dirtyCh = true
}

// ---------------------------------------------------------------------------
// Layout of chrome hit regions

func (b *Browser) tabRects() ([]geom.Rect, geom.Rect) {
	n := len(b.tabs)
	avail := float64(b.w) - 8 - 36
	w := tabMaxW
	if n > 0 && avail/float64(n) < w {
		w = math.Max(tabMinW, avail/float64(n))
	}
	out := make([]geom.Rect, n)
	x := 8.0
	for i := range out {
		out[i] = geom.RectXYWH(x, 4, w-2, tabH-4)
		x += w
	}
	return out, geom.RectXYWH(x+4, 6, 24, tabH-10)
}

func (b *Browser) buttonRect(name string) geom.Rect {
	y := tabH + (toolH-30)/2
	switch name {
	case "back":
		return geom.RectXYWH(6, y, btnW, 30)
	case "forward":
		return geom.RectXYWH(6+btnW, y, btnW, 30)
	case "reload":
		return geom.RectXYWH(6+2*btnW, y, btnW, 30)
	}
	return geom.Rect{}
}

func (b *Browser) addressRect() geom.Rect {
	x := 6 + 3*btnW + 8
	return geom.RectXYWH(x, tabH+6, float64(b.w)-x-12, toolH-12)
}

func (b *Browser) inAddressBar(x, y int) bool {
	return b.addressRect().Contains(geom.Pt(float64(x), float64(y)))
}

func (b *Browser) buttonAt(x, y float64) string {
	pt := geom.Pt(x, y)
	for _, n := range []string{"back", "forward", "reload"} {
		if b.buttonRect(n).Contains(pt) {
			return n
		}
	}
	tabs, plus := b.tabRects()
	if plus.Contains(pt) {
		return "newtab"
	}
	for i, r := range tabs {
		if r.Contains(pt) {
			if b.closeRect(r).Inset(-3, -3, -3, -3).Contains(pt) {
				return fmt.Sprintf("close%d", i)
			}
			return fmt.Sprintf("tab%d", i)
		}
	}
	return ""
}

func (b *Browser) closeRect(r geom.Rect) geom.Rect {
	return geom.RectXYWH(r.Max.X-20, r.Min.Y+(r.H()-12)/2, 12, 12)
}

func (b *Browser) handleMouse(e platform.MouseEvent) {
	b.mouseX, b.mouseY = e.X, e.Y
	t := b.cur()
	inPage := float64(e.Y) >= chromeH && e.Kind != platform.MouseLeave
	if b.pressBtn == "page" && e.Kind != platform.MouseDown {
		inPage = true // keep sending to the page while a button is held
	}
	if inPage != b.inPage && t != nil {
		if inPage {
			t.page.SendInput(platform.MouseEvent{X: e.X, Y: e.Y - int(chromeH), Kind: platform.MouseEnter, Mods: e.Mods})
		} else {
			t.page.SendInput(platform.MouseEvent{X: e.X, Y: e.Y - int(chromeH), Kind: platform.MouseLeave, Mods: e.Mods})
		}
	}
	b.inPage = inPage
	if inPage && t != nil {
		if e.Kind == platform.MouseDown {
			b.pressBtn = "page"
			if b.addrFocus {
				b.addrFocus = false
				b.addr = []rune(displayURL(t.url))
				t.editing = false
				b.dirtyCh = true
			}
		}
		if e.Kind == platform.MouseUp && e.Buttons == 0 {
			b.pressBtn = ""
		}
		e.Y -= int(chromeH)
		t.page.SendInput(e)
		b.updateCursor()
		return
	}
	x, y := float64(e.X), float64(e.Y)
	btn := b.buttonAt(x, y)
	if btn != b.hoverBtn {
		b.hoverBtn = btn
		b.dirtyCh = true
	}
	b.updateCursor()
	switch e.Kind {
	case platform.MouseDown:
		b.pressBtn = btn
		if e.Button == platform.ButtonLeft && b.inAddressBar(e.X, e.Y) {
			if !b.addrFocus {
				b.focusAddress()
			} else {
				b.caret = b.addrIndexAt(x)
				if !e.Mods.Shift() {
					b.anchor = b.caret
				}
				b.blinkStart = time.Now()
			}
			b.pressBtn = "addr"
			b.dirtyCh = true
			return
		}
		if e.Button == platform.ButtonMiddle && strings.HasPrefix(btn, "tab") {
			var i int
			fmt.Sscanf(btn, "tab%d", &i)
			b.closeTab(i)
			return
		}
		if strings.HasPrefix(btn, "tab") {
			var i int
			fmt.Sscanf(btn, "tab%d", &i)
			b.switchTab(i)
		}
		if b.addrFocus && btn != "" {
			b.blurAddress()
		}
	case platform.MouseMove:
		if b.pressBtn == "addr" && e.Buttons&platform.ButtonsLeft != 0 {
			b.caret = b.addrIndexAt(x)
			b.dirtyCh = true
		}
	case platform.MouseUp:
		pressed := b.pressBtn
		b.pressBtn = ""
		if pressed != btn || e.Button != platform.ButtonLeft {
			return
		}
		switch {
		case btn == "back" && t != nil:
			t.page.Back()
		case btn == "forward" && t != nil:
			t.page.Forward()
		case btn == "reload" && t != nil:
			if t.loading {
				t.page.Stop()
			} else {
				t.page.Reload()
			}
		case btn == "newtab":
			b.newTab("")
			b.focusAddress()
		case strings.HasPrefix(btn, "close"):
			var i int
			fmt.Sscanf(btn, "close%d", &i)
			b.closeTab(i)
		}
		b.dirtyCh = true
	}
}

func (b *Browser) blurAddress() {
	b.addrFocus = false
	if t := b.cur(); t != nil {
		t.editing = false
		b.addr = []rune(displayURL(t.url))
	}
	b.dirtyCh = true
}

func (b *Browser) addrTextX() float64 { return b.addressRect().Min.X + 12 }

func (b *Browser) addrIndexAt(x float64) int {
	p := b.painter(nil)
	x -= b.addrTextX()
	best, bd := 0, math.Inf(1)
	for i := 0; i <= len(b.addr); i++ {
		w := p.measure(string(b.addr[:i]))
		if d := math.Abs(w - x); d < bd {
			best, bd = i, d
		}
		if w > x+40 {
			break
		}
	}
	return best
}

// ---------------------------------------------------------------------------
// Keyboard

func (b *Browser) handleKey(e platform.KeyEvent) {
	t := b.cur()
	if e.Down && b.shortcut(e) {
		return
	}
	if b.addrFocus {
		if e.Down {
			b.addrKey(e)
		}
		return
	}
	if t != nil {
		t.page.SendInput(e)
	}
}

// shortcut handles browser-level shortcuts; true if consumed.
func (b *Browser) shortcut(e platform.KeyEvent) bool {
	t := b.cur()
	ctrl, alt, shift := e.Mods.Ctrl(), e.Mods.Alt(), e.Mods.Shift()
	key := strings.ToLower(e.Key)
	switch {
	case ctrl && key == "l", alt && key == "d", e.Key == "F6":
		b.focusAddress()
	case ctrl && key == "q":
		b.quit = true
	case ctrl && key == "t":
		b.newTab("")
		b.focusAddress()
	case ctrl && key == "w":
		b.closeTab(b.active)
	case ctrl && e.Key == "Tab":
		if len(b.tabs) > 1 {
			d := 1
			if shift {
				d = len(b.tabs) - 1
			}
			b.switchTab((b.active + d) % len(b.tabs))
		}
	case ctrl && (e.Key == "PageDown" || e.Key == "PageUp"):
		if len(b.tabs) > 1 {
			d := 1
			if e.Key == "PageUp" {
				d = len(b.tabs) - 1
			}
			b.switchTab((b.active + d) % len(b.tabs))
		}
	case alt && e.Key == "ArrowLeft":
		if t != nil {
			t.page.Back()
		}
	case alt && e.Key == "ArrowRight":
		if t != nil {
			t.page.Forward()
		}
	case e.Key == "F5", ctrl && key == "r":
		if t != nil {
			t.page.Reload()
		}
	case e.Key == "Escape" && t != nil && t.loading && !b.addrFocus:
		t.page.Stop()
	case ctrl && (key == "+" || key == "=" || e.Code == "NumpadAdd"):
		b.zoom(1)
	case ctrl && (key == "-" || key == "_" || e.Code == "NumpadSubtract"):
		b.zoom(-1)
	case ctrl && key == "0":
		b.zoom(0)
	case ctrl && shift && key == "d":
		b.toggleDark()
	default:
		return false
	}
	return true
}

func (b *Browser) addrKey(e platform.KeyEvent) {
	s0, s1 := b.anchor, b.caret
	if s0 > s1 {
		s0, s1 = s1, s0
	}
	replace := func(s string) {
		r := append([]rune{}, b.addr[:s0]...)
		r = append(r, []rune(s)...)
		r = append(r, b.addr[s1:]...)
		if len(r) > 8192 {
			return
		}
		b.addr = r
		b.caret = s0 + len([]rune(s))
		b.anchor = b.caret
	}
	move := func(i int) {
		i = max(0, min(i, len(b.addr)))
		b.caret = i
		if !e.Mods.Shift() {
			b.anchor = i
		}
	}
	b.blinkStart = time.Now()
	b.dirtyCh = true
	b.navSeq++ // editing drops a pending ambiguous-input lookup
	ctrl := e.Mods.Ctrl()
	switch {
	case e.Key == "Enter":
		t := b.cur()
		if t == nil {
			return
		}
		b.addrFocus = false
		t.editing = false
		b.navigateInput(t, string(b.addr))
	case e.Key == "Escape":
		b.blurAddress()
	case e.Key == "Backspace":
		if s0 == s1 && s0 > 0 {
			s0--
		}
		replace("")
	case e.Key == "Delete":
		if s0 == s1 && s1 < len(b.addr) {
			s1++
		}
		replace("")
	case e.Key == "ArrowLeft":
		if s0 != s1 && !e.Mods.Shift() {
			move(s0)
		} else {
			move(b.caret - 1)
		}
	case e.Key == "ArrowRight":
		if s0 != s1 && !e.Mods.Shift() {
			move(s1)
		} else {
			move(b.caret + 1)
		}
	case e.Key == "Home":
		move(0)
	case e.Key == "End":
		move(len(b.addr))
	case e.Key == "Tab":
		b.blurAddress()
	case ctrl && strings.EqualFold(e.Key, "a"):
		b.anchor, b.caret = 0, len(b.addr)
	case ctrl && (strings.EqualFold(e.Key, "c") || strings.EqualFold(e.Key, "x")):
		if b.clip != nil && s0 != s1 {
			_ = b.clip.WriteClipboard(string(b.addr[s0:s1]))
			if strings.EqualFold(e.Key, "x") {
				replace("")
			}
		}
	case ctrl && strings.EqualFold(e.Key, "v"):
		if b.clip != nil {
			if s, err := b.clip.ReadClipboard(); err == nil {
				s = strings.Map(func(r rune) rune {
					if r == '\n' || r == '\r' || r == '\t' {
						return ' '
					}
					return r
				}, s)
				replace(strings.TrimSpace(s))
			}
		}
	case e.Text != "" && !ctrl && !e.Mods.Alt():
		r := []rune(e.Text)
		if len(r) > 0 && r[0] >= 0x20 && r[0] != 0x7f {
			replace(e.Text)
		}
	}
}

// ---------------------------------------------------------------------------
// Painting

func (b *Browser) painter(img *image.RGBA) *painter {
	p := &painter{face: b.face, size: 13, scale: 1}
	if img != nil {
		p.c = gfx.NewCanvas(img)
	}
	return p
}

func (b *Browser) render() {
	w, h := b.win.Size()
	if w <= 0 || h <= 0 {
		return
	}
	if w != b.w || h != b.h {
		b.w, b.h = w, h
		pw, ph := b.pageSize()
		if t := b.cur(); t != nil {
			t.page.SendInput(platform.ResizeEvent{W: pw, H: ph})
		}
		b.dirtyCh, b.dirtyPg = true, true
	}
	if b.buf == nil || b.buf.Rect.Dx() != w || b.buf.Rect.Dy() != h {
		b.buf = image.NewRGBA(image.Rect(0, 0, w, h))
		b.dirtyCh, b.dirtyPg = true, true
	}
	var dirty image.Rectangle
	if b.dirtyPg {
		b.paintPage()
		dirty = dirty.Union(image.Rect(0, int(chromeH), w, h))
	} else if !b.pgRect.Empty() {
		// only the region of the page frame that changed
		dirty = dirty.Union(b.paintPageRect(b.pgRect))
	}
	b.pgRect = image.Rectangle{}
	if b.dirtyCh {
		b.paintChrome()
		dirty = dirty.Union(image.Rect(0, 0, w, int(chromeH)+3))
	}
	b.dirtyCh, b.dirtyPg = false, false
	if !dirty.Empty() {
		_ = b.win.Present(b.buf, dirty)
	}
	if t := b.cur(); t != nil {
		title := "Browser"
		if t.title != "" {
			title = t.title + " — Browser"
		}
		if title != b.lastTitle {
			b.lastTitle = title
			b.win.SetTitle(title)
		}
	}
}

func (b *Browser) paintPage() {
	t := b.cur()
	area := image.Rect(0, int(chromeH), b.w, b.h)
	if t == nil {
		fill(b.buf, area, color.RGBA{255, 255, 255, 255})
		return
	}
	t.mu.Lock()
	img := t.img
	if img != nil {
		blit(b.buf, img, 0, int(chromeH))
		// clear what the frame does not cover
		if img.Rect.Dx() < b.w {
			fill(b.buf, image.Rect(img.Rect.Dx(), int(chromeH), b.w, b.h), color.RGBA{255, 255, 255, 255})
		}
		if int(chromeH)+img.Rect.Dy() < b.h {
			fill(b.buf, image.Rect(0, int(chromeH)+img.Rect.Dy(), b.w, b.h), color.RGBA{255, 255, 255, 255})
		}
	} else {
		fill(b.buf, area, color.RGBA{255, 255, 255, 255})
	}
	t.mu.Unlock()
	if t.status != "" {
		p := b.painter(b.buf)
		s := t.status
		tw := math.Min(p.measure(s)+16, float64(b.w)*0.6)
		r := geom.RectXYWH(0, float64(b.h)-statusH, tw, statusH)
		p.rect(r, colToolbar)
		p.c.StrokeRect(r.Inset(0.5, 0.5, -1, -1), gfx.StrokeStyle{Width: 1}, colBorder)
		p.text(s, 8, p.baseline(r.Min.Y, r.H()), tw-14, colTextDim)
	}
}

// paintPageRect copies region r (page frame coordinates) of the current
// tab's frame to the window buffer and returns the window rectangle to
// present. The status bubble is redrawn when r touches it.
func (b *Browser) paintPageRect(r image.Rectangle) image.Rectangle {
	t := b.cur()
	if t == nil {
		b.paintPage()
		return image.Rect(0, int(chromeH), b.w, b.h)
	}
	area := image.Rect(0, int(chromeH), b.w, b.h)
	dst := r.Add(image.Pt(0, int(chromeH))).Intersect(area)
	t.mu.Lock()
	img := t.img
	if img != nil {
		src := dst.Sub(image.Pt(0, int(chromeH))).Intersect(img.Rect)
		for y := src.Min.Y; y < src.Max.Y; y++ {
			so := img.PixOffset(src.Min.X, y)
			do := b.buf.PixOffset(src.Min.X, y+int(chromeH))
			copy(b.buf.Pix[do:do+4*src.Dx()], img.Pix[so:so+4*src.Dx()])
		}
	}
	t.mu.Unlock()
	if t.status != "" {
		sr := image.Rect(0, b.h-int(statusH)-1, b.w, b.h)
		if dst.Overlaps(sr) {
			b.paintPage()
			return area
		}
	}
	return dst
}

func (b *Browser) paintChrome() {
	p := b.painter(b.buf)
	w := float64(b.w)
	t := b.cur()
	p.rect(geom.RectXYWH(0, 0, w, tabH), colChrome)
	// tabs
	rects, plus := b.tabRects()
	for i, r := range rects {
		tb := b.tabs[i]
		col := colTabIdle
		if i == b.active {
			col = colTabActive
		}
		var path gfx.Path
		path.RoundRect(r.Min.X, r.Min.Y, r.W(), r.H()+6, gfx.CornerRadii{{X: 7, Y: 7}, {X: 7, Y: 7}, {}, {}})
		p.c.Fill(&path, gfx.NonZero, col)
		if b.hoverBtn == fmt.Sprintf("tab%d", i) && i != b.active {
			p.round(r, 7, colHover)
		}
		title := tb.title
		if title == "" {
			title = displayURL(tb.url)
			if title == "" {
				title = "New Tab"
			}
		}
		tx := r.Min.X + 10
		if tb.loading {
			b.spinner(p, r.Min.X+14, r.Min.Y+r.H()/2, tb.loadStart)
			tx += 16
		}
		p.text(title, tx, p.baseline(r.Min.Y, r.H()), r.Max.X-24-tx, colText)
		cr := b.closeRect(r)
		if b.hoverBtn == fmt.Sprintf("close%d", i) {
			p.round(cr.Inset(-3, -3, -3, -3), 8, colHover)
		}
		p.cross(cr.Min.X+6, cr.Min.Y+6, 3.5, 1.4, colTextDim)
	}
	if b.hoverBtn == "newtab" {
		p.round(plus, 6, colHover)
	}
	p.plus(plus.Min.X+12, plus.Min.Y+plus.H()/2, 5.5, 1.6, colIcon)

	// toolbar
	p.rect(geom.RectXYWH(0, tabH, w, toolH), colToolbar)
	p.rect(geom.RectXYWH(0, chromeH-1, w, 1), colBorder)
	for _, name := range []string{"back", "forward", "reload"} {
		r := b.buttonRect(name)
		enabled := t != nil && (name == "reload" || name == "back" && t.back || name == "forward" && t.fwd)
		if b.hoverBtn == name && enabled {
			p.round(r.Inset(1, 1, 1, 1), 15, colHover)
		}
		col := colIcon
		if !enabled {
			col = colIconOff
		}
		cx, cy := r.Min.X+r.W()/2, r.Min.Y+r.H()/2
		switch name {
		case "back":
			p.arrow(cx, cy, -1, col)
		case "forward":
			p.arrow(cx, cy, 1, col)
		case "reload":
			if t != nil && t.loading {
				p.cross(cx, cy, 5, 1.8, col)
			} else {
				p.reloadIcon(cx, cy, col)
			}
		}
	}
	// address bar
	ar := b.addressRect()
	p.round(ar, ar.H()/2, colField)
	if b.addrFocus {
		p.strokeRound(ar.Inset(1, 1, 1, 1), ar.H()/2-1, 2, colFocus)
	} else {
		p.strokeRound(ar.Inset(0.5, 0.5, 0.5, 0.5), ar.H()/2, 1, colBorder)
	}
	p.c.Save()
	p.c.ClipRect(ar.Inset(2, 10, 2, 10))
	tx := b.addrTextX()
	base := p.baseline(ar.Min.Y, ar.H())
	str := string(b.addr)
	if str == "" && !b.addrFocus {
		p.text("Search or enter address", tx, base, 0, colTextDim)
	}
	// keep the caret visible
	off := 0.0
	if b.addrFocus {
		cx := p.measure(string(b.addr[:b.caret]))
		if cx > ar.W()-40 {
			off = cx - (ar.W() - 40)
		}
		s0, s1 := min(b.anchor, b.caret), max(b.anchor, b.caret)
		if s0 != s1 {
			x0 := tx - off + p.measure(string(b.addr[:s0]))
			x1 := tx - off + p.measure(string(b.addr[:s1]))
			p.rect(geom.Rect{Min: geom.Pt(x0, ar.Min.Y+6), Max: geom.Pt(x1, ar.Max.Y-6)}, colSel)
		}
	}
	p.text(str, tx-off, base, 0, colText)
	if b.addrFocus && (time.Since(b.blinkStart)/(530*time.Millisecond))%2 == 0 {
		cx := tx - off + p.measure(string(b.addr[:b.caret]))
		p.rect(geom.RectXYWH(cx, ar.Min.Y+7, 1.2, ar.H()-14), colText)
	}
	p.c.Restore()
	// zoom indicator
	if t != nil && math.Abs(t.zoom-b.cfg.DPR) > 0.01 {
		z := fmt.Sprintf("%d%%", int(math.Round(t.zoom/b.cfg.DPR*100)))
		zw := p.measure(z)
		p.text(z, ar.Max.X-zw-14, base, 0, colTextDim)
	}
	// loading progress bar
	if t != nil && t.loading {
		el := time.Since(t.loadStart).Seconds()
		frac := 1 - math.Exp(-el/1.5)
		p.rect(geom.RectXYWH(0, chromeH-2, w*(0.1+0.85*frac), 2), colProgress)
	}
}

func (b *Browser) spinner(p *painter, cx, cy float64, start time.Time) {
	a := math.Mod(time.Since(start).Seconds()*2*math.Pi, 2*math.Pi)
	var path gfx.Path
	path.Arc(cx, cy, 5.5, a, a+math.Pi*1.4, false)
	p.c.Stroke(&path, gfx.StrokeStyle{Width: 2, Cap: gfx.RoundCap}, colProgress)
}
