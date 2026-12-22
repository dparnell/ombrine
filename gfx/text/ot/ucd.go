package ot

import (
	"sort"
	"sync"

	"golang.org/x/text/unicode/norm"
)

type rng struct {
	lo, hi rune
	v      uint8
}

func lookupRng(t []rng, r rune) uint8 {
	i := sort.Search(len(t), func(i int) bool { return t[i].hi >= r })
	if i < len(t) && t[i].lo <= r {
		return t[i].v
	}
	return 0
}

// GC is a Unicode general category.
type GC uint8

// General categories (order matches gen_ucd.go gcNames).
const (
	GCCn GC = iota
	GCCc
	GCCf
	GCCo
	GCCs
	GCLl
	GCLm
	GCLo
	GCLt
	GCLu
	GCMc
	GCMe
	GCMn
	GCNd
	GCNl
	GCNo
	GCPc
	GCPd
	GCPe
	GCPf
	GCPi
	GCPo
	GCPs
	GCSc
	GCSk
	GCSm
	GCSo
	GCZl
	GCZp
	GCZs
)

var latin1GC [256]uint8

func init() {
	for r := 0; r < 256; r++ {
		latin1GC[r] = lookupRng(gcTable, rune(r))
	}
}

// GeneralCategory returns the general category of r.
func GeneralCategory(r rune) GC {
	if r >= 0 && r < 256 {
		return GC(latin1GC[r])
	}
	return GC(lookupRng(gcTable, r))
}

// IsMark reports whether r is a combining mark (Mn, Mc, Me).
func IsMark(r rune) bool {
	c := GeneralCategory(r)
	return c == GCMn || c == GCMc || c == GCMe
}

// joining types
const (
	jtU = iota
	jtR
	jtD
	jtC
	jtL
	jtT
)

func joiningType(r rune) uint8 {
	if r < 0x600 {
		if r == 0x200D { // unreachable; kept for clarity
			return jtC
		}
		return jtU
	}
	return lookupRng(jtTable, r)
}

// Script is a Unicode script as an ISO 15924 code ("Latn", "Arab", ...).
type Script string

// Common pseudo-scripts.
const (
	ScriptCommon    Script = "Zyyy"
	ScriptInherited Script = "Zinh"
	ScriptUnknown   Script = "Zzzz"
)

var latin1Script [256]uint8

func init() {
	for r := 0; r < 256; r++ {
		latin1Script[r] = lookupRng(scriptTable, rune(r))
	}
}

// ScriptOf returns the Unicode script of r.
func ScriptOf(r rune) Script {
	var i uint8
	if r >= 0 && r < 256 {
		i = latin1Script[r]
	} else {
		i = lookupRng(scriptTable, r)
	}
	if int(i) < len(scriptCodes) {
		return Script(scriptCodes[i])
	}
	return ScriptUnknown
}

// emoji property bits
const (
	emEmoji        = 1
	emPresentation = 2
	emModifier     = 4
	emModifierBase = 8
	emComponent    = 16
	emExtPict      = 32
)

func emojiProps(r rune) uint8 {
	if r < 0x23 {
		return 0
	}
	return lookupRng(emojiTable, r)
}

// IsEmoji reports the Emoji property.
func IsEmoji(r rune) bool { return emojiProps(r)&emEmoji != 0 }

// IsEmojiPresentation reports Emoji_Presentation (default emoji style).
func IsEmojiPresentation(r rune) bool { return emojiProps(r)&emPresentation != 0 }

// IsEmojiModifier reports Fitzpatrick skin tone modifiers.
func IsEmojiModifier(r rune) bool { return emojiProps(r)&emModifier != 0 }

// IsExtendedPictographic reports Extended_Pictographic.
func IsExtendedPictographic(r rune) bool { return emojiProps(r)&emExtPict != 0 }

// IsRegionalIndicator reports U+1F1E6..U+1F1FF.
func IsRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// IsDefaultIgnorable reports Default_Ignorable_Code_Point characters.
func IsDefaultIgnorable(r rune) bool {
	switch {
	case r < 0xAD:
		return false
	case r == 0xAD, r == 0x34F, r == 0x61C, r == 0x115F, r == 0x1160, r == 0x3164, r == 0xFFA0:
		return true
	case r >= 0x17B4 && r <= 0x17B5, r >= 0x180B && r <= 0x180F:
		return true
	case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2060 && r <= 0x206F:
		return true
	case r == 0xFEFF, r >= 0xFE00 && r <= 0xFE0F, r >= 0xFFF0 && r <= 0xFFF8:
		return true
	case r >= 0x1BCA0 && r <= 0x1BCA3, r >= 0x1D173 && r <= 0x1D17A, r >= 0xE0000 && r <= 0xE0FFF:
		return true
	}
	return false
}

// combining class via x/text (cached for speed)
var cccCache sync.Map

func combiningClass(r rune) uint8 {
	if r < 0x300 {
		return 0
	}
	if v, ok := cccCache.Load(r); ok {
		return v.(uint8)
	}
	var buf [4]byte
	n := encodeRune(buf[:], r)
	c := norm.NFD.Properties(buf[:n]).CCC()
	cccCache.Store(r, c)
	return c
}

func encodeRune(p []byte, r rune) int {
	switch {
	case r < 0x80:
		p[0] = byte(r)
		return 1
	case r < 0x800:
		p[0] = 0xC0 | byte(r>>6)
		p[1] = 0x80 | byte(r)&0x3F
		return 2
	case r < 0x10000:
		p[0] = 0xE0 | byte(r>>12)
		p[1] = 0x80 | byte(r>>6)&0x3F
		p[2] = 0x80 | byte(r)&0x3F
		return 3
	default:
		p[0] = 0xF0 | byte(r>>18)
		p[1] = 0x80 | byte(r>>12)&0x3F
		p[2] = 0x80 | byte(r>>6)&0x3F
		p[3] = 0x80 | byte(r)&0x3F
		return 4
	}
}

// decompose returns the canonical decomposition of r (nil if none).
func decompose(r rune) []rune {
	if r < 0xC0 {
		return nil
	}
	var buf [4]byte
	n := encodeRune(buf[:], r)
	p := norm.NFD.Properties(buf[:n])
	d := p.Decomposition()
	if len(d) == 0 {
		return nil
	}
	return []rune(string(d))
}

// compose returns the canonical composition of a + b (0 if none).
func compose(a, b rune) rune {
	// Hangul is handled by the Hangul shaper.
	var buf [8]byte
	n := encodeRune(buf[:], a)
	n += encodeRune(buf[n:], b)
	out := norm.NFC.Bytes(buf[:n])
	rs := []rune(string(out))
	if len(rs) == 1 {
		return rs[0]
	}
	return 0
}
