package x11

import (
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"browser/platform/internal/compose"
	"browser/platform/internal/ptypes"
)

// --- Compose ---

var (
	composeOnce  sync.Once
	composeTable *compose.Table
)

// loadCompose returns the user's compose table (loaded once per process;
// nil when unavailable). Tests may replace it.
var loadCompose = func() *compose.Table {
	composeOnce.Do(func() {
		t, err := compose.Load(nil)
		if err == nil {
			composeTable = t
		}
	})
	return composeTable
}

// --- HiDPI ---

const (
	minScale = 0.5
	maxScale = 8
	// maxResourceBytes bounds the RESOURCE_MANAGER read.
	maxResourceBytes = 1 << 20
)

func clampScale(s float64) float64 {
	if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
		return 1
	}
	return math.Max(minScale, math.Min(maxScale, s))
}

// parseXftDPI extracts the Xft.dpi value from a RESOURCE_MANAGER string
// (Xrm resource lines, "Xft.dpi:\t192"). ok is false if absent/invalid.
func parseXftDPI(res []byte) (dpi float64, ok bool) {
	for _, ln := range strings.Split(string(res), "\n") {
		ln = strings.TrimSpace(ln)
		name, val, found := strings.Cut(ln, ":")
		if !found || strings.TrimSpace(name) != "Xft.dpi" {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || math.IsNaN(v) || v <= 0 || v > 10000 {
			continue
		}
		dpi, ok = v, true // last one wins, as with Xrm
	}
	return dpi, ok
}

// envScale returns $BROWSER_SCALE if set to a valid number.
func envScale() (float64, bool) {
	s := os.Getenv("BROWSER_SCALE")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return clampScale(v), true
}

// readScale computes the scale factor from $BROWSER_SCALE or Xft.dpi.
func (w *Window) readScale() float64 {
	if s, ok := envScale(); ok {
		return s
	}
	if w.atoms.resourceManager == 0 {
		return 1
	}
	typ, format, val, _, err := w.c.getProperty(w.c.screen.Root, w.atoms.resourceManager, false, atomString, 0, maxResourceBytes/4)
	if err != nil || typ != atomString || format != 8 {
		return 1
	}
	dpi, ok := parseXftDPI(val)
	if !ok {
		return 1
	}
	return clampScale(dpi / 96)
}

// initScale reads the initial scale and watches the root window's
// properties for RESOURCE_MANAGER changes.
func (w *Window) initScale() {
	root := w.c.screen.Root
	// The event mask is per client; this does not affect other clients.
	w.c.sendVoid(newReq(opChangeWindowAttributes, 0, 12).u32(root).u32(cwEventMask).u32(maskPropertyChange))
	s := w.readScale()
	w.mu.Lock()
	w.scale = s
	w.mu.Unlock()
}

// updateScale re-reads the scale after a RESOURCE_MANAGER change and
// emits a ScaleEvent if it changed (event goroutine).
func (w *Window) updateScale() {
	s := w.readScale()
	w.mu.Lock()
	changed := s != w.scale
	w.scale = s
	w.mu.Unlock()
	if changed {
		w.emit(ptypes.ScaleEvent{Scale: s})
	}
}

// ScaleFactor returns the display scale factor (Xft.dpi/96, or
// $BROWSER_SCALE), implementing platform.Scaler.
func (w *Window) ScaleFactor() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.scale <= 0 {
		return 1
	}
	return w.scale
}

// --- window icon ---

// iconSizes are the sizes put in _NET_WM_ICON.
var iconSizes = []int{16, 32, 48}

// maxIconSource bounds the source image accepted by SetIcon.
const maxIconSource = 4096

// defaultIcon draws the built-in icon (a blue globe) at size n.
func defaultIcon(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	c := float64(n) / 2
	r := c - 0.5
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// 4x4 supersampling for antialiased edges.
			var cov, line float64
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					px := float64(x) + (float64(sx)+0.5)/4 - c
					py := float64(y) + (float64(sy)+0.5)/4 - c
					d := math.Hypot(px, py)
					if d > r {
						continue
					}
					cov++
					lw := math.Max(0.6, float64(n)/24)
					// Equator, two parallels, central meridian and an ellipse meridian.
					ex := px / (r * 0.5)
					ey := py / r
					switch {
					case math.Abs(py) < lw/2,
						math.Abs(math.Abs(py)-r*0.5) < lw/2,
						math.Abs(px) < lw/2,
						math.Abs(math.Hypot(ex, ey)-1)*r*0.5 < lw/2,
						d > r-lw:
						line++
					}
				}
			}
			if cov == 0 {
				continue
			}
			t := line / cov
			bg := color.RGBA{0x1e, 0x6f, 0xd9, 0xff}
			fg := color.RGBA{0xe8, 0xf4, 0xff, 0xff}
			mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t + 0.5) }
			a := cov / 16
			img.SetRGBA(x, y, color.RGBA{
				uint8(float64(mix(bg.R, fg.R)) * a), uint8(float64(mix(bg.G, fg.G)) * a),
				uint8(float64(mix(bg.B, fg.B)) * a), uint8(255 * a)})
		}
	}
	return img
}

// scaleIcon resamples src to n×n (box filter when shrinking, nearest
// when enlarging) and returns premultiplied RGBA.
func scaleIcon(src image.Image, n int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	sw, sh := b.Dx(), b.Dy()
	for y := 0; y < n; y++ {
		y0 := b.Min.Y + y*sh/n
		y1 := max(b.Min.Y+(y+1)*sh/n, y0+1)
		for x := 0; x < n; x++ {
			x0 := b.Min.X + x*sw/n
			x1 := max(b.Min.X+(x+1)*sw/n, x0+1)
			var r, g, bl, a, cnt uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					a += uint64(ca)
					cnt++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / cnt >> 8), uint8(g / cnt >> 8), uint8(bl / cnt >> 8), uint8(a / cnt >> 8)})
		}
	}
	return dst
}

// encodeNetWMIcon encodes icons as _NET_WM_ICON CARDINAL data: for each
// icon width, height, then non-premultiplied ARGB pixels row by row.
func encodeNetWMIcon(icons []*image.RGBA) []byte {
	var out []byte
	for _, img := range icons {
		b := img.Bounds()
		out = le.AppendUint32(out, uint32(b.Dx()))
		out = le.AppendUint32(out, uint32(b.Dy()))
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := img.RGBAAt(x, y)
				r, g, bl := uint32(p.R), uint32(p.G), uint32(p.B)
				if p.A != 0 && p.A != 255 { // un-premultiply
					r = min(255, (r*255+uint32(p.A)/2)/uint32(p.A))
					g = min(255, (g*255+uint32(p.A)/2)/uint32(p.A))
					bl = min(255, (bl*255+uint32(p.A)/2)/uint32(p.A))
				} else if p.A == 0 {
					r, g, bl = 0, 0, 0
				}
				out = le.AppendUint32(out, uint32(p.A)<<24|r<<16|g<<8|bl)
			}
		}
	}
	return out
}

func (w *Window) setDefaultIcon() {
	icons := make([]*image.RGBA, len(iconSizes))
	for i, n := range iconSizes {
		icons[i] = defaultIcon(n)
	}
	w.putIcon(icons)
}

func (w *Window) putIcon(icons []*image.RGBA) error {
	if w.atoms.netWMIcon == 0 {
		return errors.New("x11: _NET_WM_ICON unavailable")
	}
	return w.c.changeProperty(propModeReplace, w.id, w.atoms.netWMIcon, atomCardinal, 32, encodeNetWMIcon(icons))
}

// SetIcon sets the window icon (_NET_WM_ICON) from img, resampled to
// 16, 32 and 48 pixels. It implements platform.Iconer.
func (w *Window) SetIcon(img image.Image) error {
	if img == nil {
		return errors.New("x11: nil icon")
	}
	b := img.Bounds()
	if b.Empty() || b.Dx() > maxIconSource || b.Dy() > maxIconSource {
		return errors.New("x11: bad icon size")
	}
	icons := make([]*image.RGBA, len(iconSizes))
	for i, n := range iconSizes {
		icons[i] = scaleIcon(img, n)
	}
	return w.putIcon(icons)
}

// --- fullscreen ---

// wmRunning reports whether an EWMH window manager is running
// (_NET_SUPPORTING_WM_CHECK on the root names a window that names itself).
func (w *Window) wmRunning() bool {
	a := w.atoms.netSupportingWMCheck
	if a == 0 {
		return false
	}
	typ, format, val, _, err := w.c.getProperty(w.c.screen.Root, a, false, atomWindow, 0, 1)
	if err != nil || typ != atomWindow || format != 32 || len(val) < 4 {
		return false
	}
	child := le.Uint32(val)
	typ, format, val, _, err = w.c.getProperty(child, a, false, atomWindow, 0, 1)
	return err == nil && typ == atomWindow && format == 32 && len(val) >= 4 && le.Uint32(val) == child
}

// IsFullscreen reports whether the window is fullscreen (as last reported
// by the window manager, or applied by the no-WM fallback).
func (w *Window) IsFullscreen() bool {
	w.fsMu.Lock()
	defer w.fsMu.Unlock()
	return w.fullscreen
}

// SetFullscreen asks the window manager to make the window fullscreen
// (_NET_WM_STATE_FULLSCREEN) or to leave fullscreen. Without a window
// manager the window is resized to cover the screen. It implements
// platform.Fullscreener; a ResizeEvent follows.
func (w *Window) SetFullscreen(on bool) error {
	a := &w.atoms
	if a.netWMState == 0 || a.netWMStateFullscreen == 0 {
		return errors.New("x11: fullscreen atoms unavailable")
	}
	w.fsMu.Lock()
	defer w.fsMu.Unlock()
	c := w.c
	if w.fsFallback || !w.wmRunning() {
		return w.fallbackFullscreen(on)
	}
	var ev [32]byte
	ev[0] = evClientMessage
	ev[1] = 32
	le.PutUint32(ev[4:], w.id)
	le.PutUint32(ev[8:], a.netWMState)
	action := uint32(0) // _NET_WM_STATE_REMOVE
	if on {
		action = 1 // _NET_WM_STATE_ADD
	}
	le.PutUint32(ev[12:], action)
	le.PutUint32(ev[16:], a.netWMStateFullscreen)
	le.PutUint32(ev[24:], 1) // source: application
	const substructureNotify, substructureRedirect = 1 << 19, 1 << 20
	return c.sendEvent(false, c.screen.Root, substructureNotify|substructureRedirect, ev)
}

// fallbackFullscreen resizes the window itself (no window manager).
// Caller holds fsMu.
func (w *Window) fallbackFullscreen(on bool) error {
	c := w.c
	if on == w.fullscreen {
		return nil
	}
	const cfgX, cfgY, cfgW, cfgH, cfgBorder, cfgStack = 1, 2, 4, 8, 16, 64
	if on {
		data, err := c.roundTrip(newReq(opGetGeometry, 0, 4).u32(w.id))
		if err != nil {
			return err
		}
		if len(data) < 24 {
			return errors.New("x11: short GetGeometry reply")
		}
		x, y := i16at(data[12:]), i16at(data[14:])
		gw, gh := int(le.Uint16(data[16:])), int(le.Uint16(data[18:]))
		w.fsSaved = image.Rect(x, y, x+gw, y+gh)
		sw, sh := uint32(c.screen.Width), uint32(c.screen.Height)
		if sw == 0 || sh == 0 {
			return errors.New("x11: unknown screen size")
		}
		r := newReq(opConfigureWindow, 0, 32).u32(w.id).u16(cfgX | cfgY | cfgW | cfgH | cfgBorder | cfgStack).zero(2).
			u32(0).u32(0).u32(sw).u32(sh).u32(0).u32(0 /* Above */)
		if err := c.sendVoid(r); err != nil {
			return err
		}
		c.changeProperty(propModeReplace, w.id, w.atoms.netWMState, atomAtom, 32, u32list(w.atoms.netWMStateFullscreen))
		w.fullscreen, w.fsFallback = true, true
		return nil
	}
	s := w.fsSaved
	if s.Dx() <= 0 || s.Dy() <= 0 {
		s = image.Rect(0, 0, 640, 480)
	}
	r := newReq(opConfigureWindow, 0, 24).u32(w.id).u16(cfgX | cfgY | cfgW | cfgH).zero(2).
		u32(uint32(int32(s.Min.X))).u32(uint32(int32(s.Min.Y))).u32(uint32(s.Dx())).u32(uint32(s.Dy()))
	if err := c.sendVoid(r); err != nil {
		return err
	}
	c.changeProperty(propModeReplace, w.id, w.atoms.netWMState, atomAtom, 32, nil)
	w.fullscreen, w.fsFallback = false, false
	return nil
}

// updateFullscreenState re-reads _NET_WM_STATE after a change (event
// goroutine).
func (w *Window) updateFullscreenState() {
	// Hold fsMu across the read so that a concurrent SetFullscreen is
	// ordered entirely before or after it.
	w.fsMu.Lock()
	defer w.fsMu.Unlock()
	typ, format, val, _, err := w.c.getProperty(w.id, w.atoms.netWMState, false, atomAtom, 0, 64)
	if err != nil {
		return
	}
	fs := false
	if typ == atomAtom && format == 32 {
		for i := 0; i+4 <= len(val); i += 4 {
			if le.Uint32(val[i:]) == w.atoms.netWMStateFullscreen {
				fs = true
			}
		}
	}
	if !w.fsFallback {
		w.fullscreen = fs
	}
}
