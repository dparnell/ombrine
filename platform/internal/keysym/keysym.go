// Package keysym holds the window-system-neutral X keysym tables shared by
// the X11 and Wayland backends: keysym <-> Unicode, keysym names (as used
// by XKB keymaps and Compose files), DOM key values for keysyms and DOM
// code values for Linux evdev scancodes.
package keysym

import (
	"browser/platform/internal/ptypes"

	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Selected keysyms.
const (
	NoSymbol       = 0
	VoidSymbol     = 0xffffff
	BackSpace      = 0xff08
	Tab            = 0xff09
	Return         = 0xff0d
	Escape         = 0xff1b
	MultiKey       = 0xff20 // Compose
	NumLock        = 0xff7f
	ModeSwitch     = 0xff7e
	ISOLevel3Shift = 0xfe03
	ISOLevel3Latch = 0xfe04
	ISOLevel3Lock  = 0xfe05
	ISOLevel5Shift = 0xfe11
	ISOLevel5Latch = 0xfe12
	ISOLevel5Lock  = 0xfe13
	ISOLockFirst   = 0xfe01 // first of the ISO_* lock/latch/group keysyms
	ISOLockLast    = 0xfe0f
	CapsLock       = 0xffe5
	ShiftLock      = 0xffe6
	ShiftL         = 0xffe1
	ShiftR         = 0xffe2
	ControlL       = 0xffe3
	ControlR       = 0xffe4
	MetaL          = 0xffe7
	MetaR          = 0xffe8
	AltL           = 0xffe9
	AltR           = 0xffea
	SuperL         = 0xffeb
	SuperR         = 0xffec
	HyperL         = 0xffed
	HyperR         = 0xffee
	ScrollLock     = 0xff14
	DeadFirst      = 0xfe50
	DeadLast       = 0xfe93
)

// IsModifier reports whether ks is a modifier, lock or group-switch key
// (keys that never produce text, never repeat and are transparent to
// Compose sequences).
func IsModifier(ks uint32) bool {
	switch {
	case ks >= ShiftL && ks <= HyperR:
		return true
	case ks >= ISOLockFirst && ks <= ISOLevel5Lock:
		return true
	case ks == ModeSwitch || ks == NumLock:
		return true
	}
	return false
}

// IsDead reports whether ks is a dead (combining) keysym.
func IsDead(ks uint32) bool { return ks >= DeadFirst && ks <= DeadLast }

// IsKeypad reports whether ks is a keypad keysym.
func IsKeypad(ks uint32) bool {
	return (ks >= 0xff80 && ks <= 0xffbd) || (ks >= 0x11000000 && ks <= 0x1100ffff)
}

// ToRune converts a keysym to the Unicode character it produces, or -1.
func ToRune(ks uint32) rune {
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

// FromRune converts a Unicode character to a keysym (0 if none).
func FromRune(r rune) uint32 {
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
	if r >= 0x100 && r <= 0x10ffff && utf8.ValidRune(r) {
		return 0x01000000 | uint32(r)
	}
	return 0
}

// Case returns the lowercase and uppercase forms of a keysym.
func Case(ks uint32) (lower, upper uint32) {
	r := ToRune(ks)
	if r < 0 || IsKeypad(ks) || (ks >= 0xff00 && ks <= 0xffff) {
		return ks, ks
	}
	lo, up := unicode.ToLower(r), unicode.ToUpper(r)
	lower, upper = ks, ks
	if lo != r {
		if k := FromRune(lo); k != 0 {
			lower = k
		}
	}
	if up != r {
		if k := FromRune(up); k != 0 {
			upper = k
		}
	}
	return lower, upper
}

// IsLower / IsUpper report whether ks is a cased letter of that case.
func IsLower(ks uint32) bool { lo, up := Case(ks); return lo != up && ks == lo }
func IsUpper(ks uint32) bool { lo, up := Case(ks); return lo != up && ks == up }

type nameEntry struct {
	name string
	ks   uint32
}

// maxNameLen bounds keysym names accepted by FromName.
const maxNameLen = 64

// FromName returns the keysym for an X keysym name ("a", "Shift_L",
// "dead_acute", "XF86AudioMute"), a Unicode name "U20AC" or a numeric
// "0x1234" form.
func FromName(name string) (uint32, bool) {
	if name == "" || len(name) > maxNameLen {
		return 0, false
	}
	i := sort.Search(len(nameTable), func(i int) bool { return nameTable[i].name >= name })
	if i < len(nameTable) && nameTable[i].name == name {
		return nameTable[i].ks, true
	}
	if len(name) >= 2 && (name[0] == 'U' || name[0] == 'u') && len(name) <= 9 {
		if v, err := strconv.ParseUint(name[1:], 16, 32); err == nil && isHex(name[1:]) {
			r := rune(v)
			if v <= 0x10ffff && utf8.ValidRune(r) {
				if r >= 0x20 && r <= 0x7e || r >= 0xa0 && r <= 0xff {
					return uint32(r), true
				}
				return 0x01000000 | uint32(v), true
			}
		}
	}
	if len(name) > 2 && name[0] == '0' && (name[1] == 'x' || name[1] == 'X') && len(name) <= 10 && isHex(name[2:]) {
		if v, err := strconv.ParseUint(name[2:], 16, 32); err == nil {
			return uint32(v), true
		}
	}
	// Case-insensitive fallback (xkbcommon accepts e.g. "Shift_l").
	// The folded table is built once, so lookups of unknown names stay
	// O(log n) even for hostile inputs full of them.
	lowerNamesOnce.Do(func() {
		lowerNames = make(map[string]uint32, len(nameTable))
		for _, e := range nameTable {
			l := strings.ToLower(e.name)
			if _, dup := lowerNames[l]; !dup {
				lowerNames[l] = e.ks
			}
		}
	})
	ks, ok := lowerNames[strings.ToLower(name)]
	return ks, ok
}

var (
	lowerNamesOnce sync.Once
	lowerNames     map[string]uint32
)

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// Name returns the canonical name of a keysym ("" if unnamed; Unicode
// keysyms without a legacy name are returned as "U+XXXX" style "UXXXX").
func Name(ks uint32) string {
	if n, ok := canonicalNames[ks]; ok {
		return n
	}
	if ks >= 0x01000100 && ks <= 0x0110ffff {
		return "U" + strings.ToUpper(strconv.FormatUint(uint64(ks-0x01000000), 16))
	}
	return ""
}

// ModFor returns the modifier a modifier key itself controls (used to
// make keydown/keyup of modifier keys report the post-event state).
func ModFor(ks uint32) ptypes.Mods {
	switch ks {
	case ShiftL, ShiftR:
		return ptypes.ModShift
	case ControlL, ControlR:
		return ptypes.ModCtrl
	case AltL, AltR:
		return ptypes.ModAlt
	case MetaL, MetaR, SuperL, SuperR:
		return ptypes.ModMeta
	case ISOLevel3Shift, ModeSwitch:
		return ptypes.ModAltGraph
	}
	return 0
}
