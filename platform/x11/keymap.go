package x11

import (
	"errors"
	"sync"
	"unicode"
	"unicode/utf8"

	"browser/platform/internal/ptypes"
)

// Selected keysyms.
const (
	ksNoSymbol       = 0
	ksNumLock        = 0xff7f
	ksModeSwitch     = 0xff7e
	ksISOLevel3Shift = 0xfe03
	ksISOLevel5Shift = 0xfe11
	ksCapsLock       = 0xffe5
	ksShiftLock      = 0xffe6
	ksShiftL         = 0xffe1
	ksShiftR         = 0xffe2
	ksControlL       = 0xffe3
	ksControlR       = 0xffe4
	ksMetaL          = 0xffe7
	ksMetaR          = 0xffe8
	ksAltL           = 0xffe9
	ksAltR           = 0xffea
	ksSuperL         = 0xffeb
	ksSuperR         = 0xffec
	ksHyperL         = 0xffed
	ksHyperR         = 0xffee
)

// keymap is the core keyboard mapping plus derived modifier roles.
type keymap struct {
	minKeycode byte
	count      int
	per        int
	syms       []uint32

	lockIsCaps     bool // Lock modifier interpreted as CapsLock (vs ShiftLock)
	lockIsShift    bool
	numLockMask    uint16
	modeSwitchMask uint16
	level3Mask     uint16
	altMask        uint16
	metaMask       uint16 // Meta and Super
}

// maxKeysymsPerKeycode bounds the mapping size from the server.
const maxKeysymsPerKeycode = 64

func (c *conn) loadKeymap() (*keymap, error) {
	min, max := c.setup.MinKeycode, c.setup.MaxKeycode
	if min < 8 {
		min = 8
	}
	if max < min {
		return nil, errors.New("x11: bad keycode range")
	}
	count := int(max) - int(min) + 1
	ck1, err := c.send(newReq(opGetKeyboardMapping, 0, 4).u8(min).u8(byte(count)).zero(2), nil, true)
	if err != nil {
		return nil, err
	}
	ck2, err := c.send(newReq(opGetModifierMapping, 0, 0), nil, true)
	if err != nil {
		return nil, err
	}
	kdata, err1 := c.wait(ck1)
	mdata, err2 := c.wait(ck2)
	if err1 != nil {
		return nil, err1
	}
	if err2 != nil {
		return nil, err2
	}
	return parseKeymap(min, count, kdata, mdata)
}

func parseKeymap(min byte, count int, kdata, mdata []byte) (*keymap, error) {
	if len(kdata) < 32 || len(mdata) < 32 {
		return nil, errors.New("x11: short keyboard reply")
	}
	km := &keymap{minKeycode: min, count: count, per: int(kdata[1])}
	if km.per == 0 || km.per > maxKeysymsPerKeycode {
		return nil, errors.New("x11: bad keysyms-per-keycode")
	}
	n := count * km.per
	if len(kdata) < 32+4*n {
		// Accept what we got (truncate the count).
		km.count = (len(kdata) - 32) / 4 / km.per
		n = km.count * km.per
	}
	km.syms = make([]uint32, n)
	for i := range km.syms {
		km.syms[i] = le.Uint32(kdata[32+4*i:])
	}
	kpm := int(mdata[1])
	if len(mdata) < 32+8*kpm {
		kpm = (len(mdata) - 32) / 8
	}
	for mod := 0; mod < 8; mod++ {
		for j := 0; j < kpm; j++ {
			kc := mdata[32+mod*kpm+j]
			if kc == 0 {
				continue
			}
			for col := 0; col < km.per; col++ {
				sym := km.sym(kc, col)
				bit := uint16(1) << mod
				switch sym {
				case ksCapsLock:
					if mod == 1 {
						km.lockIsCaps = true
					}
				case ksShiftLock:
					if mod == 1 && !km.lockIsCaps {
						km.lockIsShift = true
					}
				case ksNumLock:
					km.numLockMask |= bit
				case ksModeSwitch:
					km.modeSwitchMask |= bit
				case ksISOLevel3Shift:
					km.level3Mask |= bit
				case ksAltL, ksAltR:
					km.altMask |= bit
				case ksMetaL, ksMetaR, ksSuperL, ksSuperR:
					km.metaMask |= bit
				}
			}
		}
	}
	// Shift, Lock and Control are never roles of the ModN bits.
	notRole := uint16(stShift | stLock | stControl)
	km.numLockMask &^= notRole
	km.modeSwitchMask &^= notRole
	km.level3Mask &^= notRole
	km.altMask &^= notRole
	km.metaMask &^= notRole
	if km.altMask == 0 {
		km.altMask = stMod1
	}
	km.metaMask &^= km.altMask
	return km, nil
}

func (km *keymap) sym(kc byte, col int) uint32 {
	if kc < km.minKeycode || col >= km.per {
		return 0
	}
	i := int(kc-km.minKeycode)*km.per + col
	if i >= len(km.syms) {
		return 0
	}
	return km.syms[i]
}

// lookup translates a keycode + core state into a keysym following the
// X11 protocol rules (section 5), extended with the XKB-to-core column
// layout for level 3 (AltGr): columns are [G1L1 G1L2 G2L1 G2L2 G1L3 G1L4].
func (km *keymap) lookup(kc byte, state uint16) uint32 {
	if km == nil {
		return 0
	}
	group := (state >> 13) & 3 // XKB group (only reported to XKB-aware clients)
	col := 0
	switch {
	case state&km.level3Mask != 0 && km.sym(kc, 4) != 0:
		col = 4
	case (state&km.modeSwitchMask != 0 || group > 0) && (km.sym(kc, 2) != 0 || km.sym(kc, 3) != 0):
		col = 2
	}
	k1, k2 := km.sym(kc, col), km.sym(kc, col+1)
	if col > 0 && k1 == 0 && k2 == 0 {
		k1, k2 = km.sym(kc, 0), km.sym(kc, 1)
	}
	if k2 == ksNoSymbol {
		lo, up := keysymCase(k1)
		if lo != up {
			k1, k2 = lo, up
		} else {
			k2 = k1
		}
	}
	shift := state&stShift != 0
	lock := state&stLock != 0
	if state&km.numLockMask != 0 && isKeypad(k2) {
		if shift || (lock && km.lockIsShift) {
			return k1
		}
		return k2
	}
	switch {
	case !shift && !lock:
		return k1
	case !shift && lock && km.lockIsCaps:
		_, up := keysymCase(k1)
		return up
	case shift && lock && km.lockIsCaps:
		_, up := keysymCase(k2)
		return up
	case shift || (lock && km.lockIsShift):
		return k2
	}
	return k1
}

func isKeypad(ks uint32) bool {
	return (ks >= 0xff80 && ks <= 0xffbd) || (ks >= 0x11000000 && ks <= 0x1100ffff)
}

// mods converts a core state to ptypes.Mods.
func (km *keymap) mods(state uint16) ptypes.Mods {
	var m ptypes.Mods
	if state&stShift != 0 {
		m |= ptypes.ModShift
	}
	if state&stControl != 0 {
		m |= ptypes.ModCtrl
	}
	if km == nil {
		if state&stMod1 != 0 {
			m |= ptypes.ModAlt
		}
		return m
	}
	if state&km.altMask != 0 {
		m |= ptypes.ModAlt
	}
	if state&km.metaMask != 0 {
		m |= ptypes.ModMeta
	}
	if state&(km.level3Mask|km.modeSwitchMask) != 0 {
		m |= ptypes.ModAltGraph
	}
	if state&stLock != 0 && km.lockIsCaps {
		m |= ptypes.ModCapsLock
	}
	if state&km.numLockMask != 0 {
		m |= ptypes.ModNumLock
	}
	return m
}

// modForKeysym returns the modifier a modifier key itself controls (used
// to make keydown/keyup of modifier keys report the post-event state).
func modForKeysym(ks uint32) ptypes.Mods {
	switch ks {
	case ksShiftL, ksShiftR:
		return ptypes.ModShift
	case ksControlL, ksControlR:
		return ptypes.ModCtrl
	case ksAltL, ksAltR:
		return ptypes.ModAlt
	case ksMetaL, ksMetaR, ksSuperL, ksSuperR:
		return ptypes.ModMeta
	case ksISOLevel3Shift, ksModeSwitch:
		return ptypes.ModAltGraph
	}
	return 0
}

// --- keysym <-> Unicode ---

// KeysymToRune converts a keysym to the Unicode character it produces,
// or -1 if it has none.
func KeysymToRune(ks uint32) rune {
	if ks >= 0x01000100 && ks <= 0x0110ffff {
		r := rune(ks - 0x01000000)
		if utf8.ValidRune(r) {
			return r
		}
		return -1
	}
	if (ks >= 0x20 && ks <= 0x7e) || (ks >= 0xa0 && ks <= 0xff) {
		return rune(ks)
	}
	if r, ok := keysymUCS[ks]; ok {
		return r
	}
	return -1
}

var (
	ucsKeysymOnce sync.Once
	ucsKeysym     map[rune]uint32
)

// RuneToKeysym converts a Unicode character to a keysym.
func RuneToKeysym(r rune) uint32 {
	if (r >= 0x20 && r <= 0x7e) || (r >= 0xa0 && r <= 0xff) {
		return uint32(r)
	}
	ucsKeysymOnce.Do(func() {
		ucsKeysym = make(map[rune]uint32, len(keysymUCS))
		for ks, u := range keysymUCS {
			if ks >= 0xff00 && ks <= 0xffff {
				continue // function/keypad keysyms
			}
			if old, ok := ucsKeysym[u]; !ok || ks < old {
				ucsKeysym[u] = ks
			}
		}
	})
	if ks, ok := ucsKeysym[r]; ok {
		return ks
	}
	if r >= 0x100 && r <= 0x10ffff {
		return 0x01000000 | uint32(r)
	}
	return 0
}

// keysymCase returns the lowercase and uppercase forms of a keysym.
func keysymCase(ks uint32) (lower, upper uint32) {
	r := KeysymToRune(ks)
	if r < 0 || isKeypad(ks) || (ks >= 0xff00 && ks <= 0xffff) {
		return ks, ks
	}
	lo, up := unicode.ToLower(r), unicode.ToUpper(r)
	lower, upper = ks, ks
	if lo != r {
		if k := RuneToKeysym(lo); k != 0 {
			lower = k
		}
	}
	if up != r {
		// Special cases without a single-rune uppercase (ß, ÿ handled by ToUpper).
		if k := RuneToKeysym(up); k != 0 {
			upper = k
		}
	}
	return lower, upper
}
