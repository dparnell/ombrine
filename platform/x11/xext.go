package x11

import "errors"

// xkbDetectableAutoRepeat enables XKB "detectable auto-repeat" so that
// auto-repeat sends only KeyPress events (no synthetic releases). It
// returns false if XKEYBOARD is unavailable or refuses.
func (c *conn) xkbDetectableAutoRepeat() bool {
	e, err := c.queryExtension("XKEYBOARD")
	if err != nil || !e.present {
		return false
	}
	// XkbUseExtension(wantedMajor=1, wantedMinor=0)
	data, err := c.roundTrip(newReq(e.major, 0, 4).u16(1).u16(0))
	if err != nil || len(data) < 12 || data[1] == 0 {
		return false
	}
	const useCoreKbd = 0x100
	// XkbSelectEvents(UseCoreKbd, NewKeyboardNotify|MapNotify): once a
	// client has initialized XKB the server stops sending it core
	// MappingNotify events, so keyboard remapping must be followed via
	// XKB events instead.
	const xkbNewKeyboardNotifyMask, xkbMapNotifyMask = 1 << 0, 1 << 1
	const sel = xkbNewKeyboardNotifyMask | xkbMapNotifyMask
	const allMapParts = 0xff // MapNotify details live in affectMap/map
	if c.sendVoid(newReq(e.major, 1, 12).u16(useCoreKbd).u16(sel).u16(0).u16(sel).u16(allMapParts).u16(allMapParts)) == nil {
		c.extMu.Lock()
		c.xkbEventBase, c.xkbEvents = e.firstEvent, true
		c.extMu.Unlock()
	}
	// XkbPerClientFlags(deviceSpec=UseCoreKbd, change=value=DetectableAutoRepeat)
	const detectableAutoRepeat = 1
	r := newReq(e.major, 21, 24).u16(useCoreKbd).zero(2).
		u32(detectableAutoRepeat).u32(detectableAutoRepeat).u32(0).u32(0).u32(0)
	data, err = c.roundTrip(r)
	if err != nil || len(data) < 16 {
		return false
	}
	return le.Uint32(data[12:])&detectableAutoRepeat != 0
}

// XTEST fake input event types.
const (
	xtestKeyPress      = 2
	xtestKeyRelease    = 3
	xtestButtonPress   = 4
	xtestButtonRelease = 5
	xtestMotion        = 6
)

var errNoXTest = errors.New("x11: XTEST extension not available")

// xtestFakeInput synthesizes an input event with the XTEST extension
// (used by integration tests). For motion, detail is 0 and x,y are root
// coordinates.
func (c *conn) xtestFakeInput(typ, detail byte, x, y int16) error {
	e, err := c.queryExtension("XTEST")
	if err != nil {
		return err
	}
	if !e.present {
		return errNoXTest
	}
	r := newReq(e.major, 2, 32).u8(typ).u8(detail).zero(2).u32(0 /* CurrentTime */).
		u32(c.screen.Root).zero(8).i16(x).i16(y).zero(7).u8(0)
	return c.sendVoid(r)
}

// keycodeForKeysym finds a keycode producing ks in column 0 or 1
// (returns shift=true for column 1).
func (km *keymap) keycodeForKeysym(ks uint32) (kc byte, shift bool, ok bool) {
	if km == nil {
		return 0, false, false
	}
	for col := 0; col < 2 && col < km.per; col++ {
		for i := 0; i < km.count; i++ {
			k := byte(int(km.minKeycode) + i)
			if km.sym(k, col) == ks {
				return k, col == 1, true
			}
		}
	}
	return 0, false, false
}
