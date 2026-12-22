package svg

import (
	"math"
	"strings"

	"browser/css"
)

// unit is an SVG/CSS length unit.
type unit uint8

const (
	uNumber unit = iota // user units (px)
	uPct
	uPx
	uEm
	uEx
	uIn
	uCm
	uMm
	uPt
	uPc
	uQ
	uRem
	uVw
	uVh
	uVmin
	uVmax
	uCh
)

var unitNames = map[string]unit{
	"px": uPx, "em": uEm, "ex": uEx, "in": uIn, "cm": uCm, "mm": uMm, "pt": uPt, "pc": uPc,
	"q": uQ, "rem": uRem, "vw": uVw, "vh": uVh, "vmin": uVmin, "vmax": uVmax, "ch": uCh,
}

// Length is a parsed SVG length attribute value.
type Length struct {
	V float64
	U unit
}

// axis selects the percentage base.
type axis uint8

const (
	axisX axis = iota
	axisY
	axisOther // sqrt((w²+h²)/2)
)

// parseLength parses "<number><unit>?" or "<number>%".
func parseLength(s string) (Length, bool) {
	s = strings.TrimSpace(s)
	p := scanner{s: s}
	v, ok := p.number()
	if !ok {
		return Length{}, false
	}
	rest := s[p.i:]
	if rest == "" {
		return Length{V: v}, true
	}
	if rest == "%" {
		return Length{V: v, U: uPct}, true
	}
	u, ok := unitNames[strings.ToLower(rest)]
	if !ok {
		return Length{}, false
	}
	return Length{V: v, U: u}, true
}

// parseLengthList parses a list of lengths (text x/y/dx/dy, dasharray).
func parseLengthList(s string) ([]Length, bool) {
	p := scanner{s: s}
	p.skipWsp()
	var out []Length
	for !p.eof() {
		start := p.i
		if _, ok := p.number(); !ok {
			return out, false
		}
		for !p.eof() && !isWsp(p.peek()) && p.peek() != ',' {
			p.i++
		}
		l, ok := parseLength(s[start:p.i])
		if !ok {
			return out, false
		}
		out = append(out, l)
		if len(out) > maxListLen {
			return out, false
		}
		if p.skipCommaWsp() && p.eof() {
			return out, false
		}
	}
	return out, true
}

// lenCtx carries what is needed to resolve lengths to user units.
type lenCtx struct {
	vpW, vpH     float64 // nearest viewport size (user units)
	fontSize     float64 // element font size (px)
	rootFontSize float64
	screenW      float64 // initial containing block for vw/vh
	screenH      float64
}

func (lc *lenCtx) base(ax axis) float64 {
	switch ax {
	case axisX:
		return lc.vpW
	case axisY:
		return lc.vpH
	}
	return math.Sqrt((lc.vpW*lc.vpW + lc.vpH*lc.vpH) / 2)
}

// resolve converts l to user units.
func (l Length) resolve(lc *lenCtx, ax axis) float64 {
	fs := lc.fontSize
	if fs <= 0 {
		fs = 16
	}
	rfs := lc.rootFontSize
	if rfs <= 0 {
		rfs = 16
	}
	v := l.V
	switch l.U {
	case uNumber, uPx:
	case uPct:
		v = v / 100 * lc.base(ax)
	case uEm:
		v *= fs
	case uEx:
		v *= fs / 2
	case uCh:
		v *= fs / 2
	case uRem:
		v *= rfs
	case uIn:
		v *= 96
	case uCm:
		v *= 96 / 2.54
	case uMm:
		v *= 96 / 25.4
	case uQ:
		v *= 96 / 101.6
	case uPt:
		v *= 96.0 / 72
	case uPc:
		v *= 16
	case uVw:
		v *= lc.screenW / 100
	case uVh:
		v *= lc.screenH / 100
	case uVmin:
		v *= math.Min(lc.screenW, lc.screenH) / 100
	case uVmax:
		v *= math.Max(lc.screenW, lc.screenH) / 100
	}
	if !finite(v) {
		return 0
	}
	return clampCoord(v)
}

// fraction resolves l in objectBoundingBox units: numbers and percentages
// are fractions of the box (other units resolve as user units).
func (l Length) fraction(lc *lenCtx) float64 {
	if l.U == uPct {
		return l.V / 100
	}
	return l.resolve(lc, axisX)
}

// resolveCSS resolves a computed css.Length (px, %, calc) to user units.
func resolveCSS(l css.Length, lc *lenCtx, ax axis) float64 {
	v := l.Resolve(lc.base(ax), lc.fontSize, lc.rootFontSize, css.Viewport{Width: lc.screenW, Height: lc.screenH})
	if !finite(v) {
		return 0
	}
	return clampCoord(v)
}

// attrLength reads a length attribute with a default.
func attrLength(n interface {
	GetAttribute(string) (string, bool)
}, name string, def Length) Length {
	if s, ok := n.GetAttribute(name); ok {
		if l, ok := parseLength(s); ok {
			return l
		}
	}
	return def
}
