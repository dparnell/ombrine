package layout

import (
	"math"

	"browser/gfx"
)

// maxPathCommands bounds the work done for one path() / d string.
const maxPathCommands = 20000

// parsePathData parses SVG path data (as used by CSS path() shapes) into a
// gfx path. Parsing stops at the first error, keeping what was parsed so
// far (SVG error handling). ok is false when nothing could be parsed.
func parsePathData(d string) (*gfx.Path, bool) {
	p := gfx.NewPath()
	s := pathScanner{s: d}
	var cmd byte
	var cx, cy, sx, sy float64 // current point, subpath start
	var lcx, lcy float64       // last control point
	var lastCmd byte           // for smooth curves
	for n := 0; n < maxPathCommands; n++ {
		s.skipWS()
		if s.i >= len(s.s) {
			break
		}
		c := s.s[s.i]
		if isPathCmd(c) {
			cmd = c
			s.i++
		} else if cmd == 0 || !s.startsNumber() {
			break
		} else if cmd == 'M' {
			cmd = 'L'
		} else if cmd == 'm' {
			cmd = 'l'
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20
		if n == 0 && up != 'M' {
			return nil, false // path data must start with a moveto
		}
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = cx, cy
		}
		args := func(k int) ([]float64, bool) {
			out := make([]float64, k)
			for i := range out {
				if up == 'A' && (i == 3 || i == 4) {
					f, ok := s.flag()
					if !ok {
						return nil, false
					}
					out[i] = f
					continue
				}
				v, ok := s.number()
				if !ok {
					return nil, false
				}
				out[i] = v
			}
			return out, true
		}
		switch up {
		case 'Z':
			p.Close()
			cx, cy = sx, sy
			lastCmd = 'Z'
			continue
		case 'M':
			a, ok := args(2)
			if !ok {
				return p, !p.Empty()
			}
			cx, cy = ox+a[0], oy+a[1]
			sx, sy = cx, cy
			p.MoveTo(cx, cy)
		case 'L':
			a, ok := args(2)
			if !ok {
				return p, !p.Empty()
			}
			cx, cy = ox+a[0], oy+a[1]
			p.LineTo(cx, cy)
		case 'H':
			a, ok := args(1)
			if !ok {
				return p, !p.Empty()
			}
			cx = ox + a[0]
			p.LineTo(cx, cy)
		case 'V':
			a, ok := args(1)
			if !ok {
				return p, !p.Empty()
			}
			cy = oy + a[0]
			p.LineTo(cx, cy)
		case 'C', 'S':
			var x1, y1, x2, y2, x, y float64
			if up == 'C' {
				a, ok := args(6)
				if !ok {
					return p, !p.Empty()
				}
				x1, y1, x2, y2, x, y = ox+a[0], oy+a[1], ox+a[2], oy+a[3], ox+a[4], oy+a[5]
			} else {
				a, ok := args(4)
				if !ok {
					return p, !p.Empty()
				}
				x1, y1 = cx, cy
				if lastCmd == 'C' || lastCmd == 'S' {
					x1, y1 = 2*cx-lcx, 2*cy-lcy
				}
				x2, y2, x, y = ox+a[0], oy+a[1], ox+a[2], oy+a[3]
			}
			p.CubicTo(x1, y1, x2, y2, x, y)
			lcx, lcy = x2, y2
			cx, cy = x, y
		case 'Q', 'T':
			var x1, y1, x, y float64
			if up == 'Q' {
				a, ok := args(4)
				if !ok {
					return p, !p.Empty()
				}
				x1, y1, x, y = ox+a[0], oy+a[1], ox+a[2], oy+a[3]
			} else {
				a, ok := args(2)
				if !ok {
					return p, !p.Empty()
				}
				x1, y1 = cx, cy
				if lastCmd == 'Q' || lastCmd == 'T' {
					x1, y1 = 2*cx-lcx, 2*cy-lcy
				}
				x, y = ox+a[0], oy+a[1]
			}
			p.QuadTo(x1, y1, x, y)
			lcx, lcy = x1, y1
			cx, cy = x, y
		case 'A':
			a, ok := args(7)
			if !ok {
				return p, !p.Empty()
			}
			x, y := ox+a[5], oy+a[6]
			if a[0] == 0 || a[1] == 0 {
				p.LineTo(x, y)
			} else {
				p.ArcToSVG(math.Abs(a[0]), math.Abs(a[1]), a[2], a[3] != 0, a[4] != 0, x, y)
			}
			cx, cy = x, y
		}
		lastCmd = up
	}
	return p, !p.Empty()
}

func isPathCmd(c byte) bool {
	switch c | 0x20 {
	case 'm', 'z', 'l', 'h', 'v', 'c', 's', 'q', 't', 'a':
		return true
	}
	return false
}

type pathScanner struct {
	s string
	i int
}

func (s *pathScanner) skipWS() {
	for s.i < len(s.s) {
		switch s.s[s.i] {
		case ' ', '\t', '\n', '\r', '\f':
			s.i++
		default:
			return
		}
	}
}

func (s *pathScanner) skipSep() {
	s.skipWS()
	if s.i < len(s.s) && s.s[s.i] == ',' {
		s.i++
		s.skipWS()
	}
}

func (s *pathScanner) startsNumber() bool {
	if s.i >= len(s.s) {
		return false
	}
	c := s.s[s.i]
	return c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')
}

func (s *pathScanner) flag() (float64, bool) {
	s.skipSep()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		v := float64(s.s[s.i] - '0')
		s.i++
		return v, true
	}
	return 0, false
}

// number scans an SVG number (sign, digits, fraction, exponent).
func (s *pathScanner) number() (float64, bool) {
	s.skipSep()
	start := s.i
	if s.i < len(s.s) && (s.s[s.i] == '-' || s.s[s.i] == '+') {
		s.i++
	}
	digits := 0
	mant := 0.0
	for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
		mant = mant*10 + float64(s.s[s.i]-'0')
		s.i++
		digits++
	}
	scale := 0
	if s.i < len(s.s) && s.s[s.i] == '.' {
		s.i++
		for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
			if scale < 30 {
				mant = mant*10 + float64(s.s[s.i]-'0')
				scale++
			}
			s.i++
			digits++
		}
	}
	if digits == 0 {
		s.i = start
		return 0, false
	}
	exp := 0
	if s.i+1 < len(s.s) && (s.s[s.i] == 'e' || s.s[s.i] == 'E') {
		j := s.i + 1
		neg := false
		if s.s[j] == '-' || s.s[j] == '+' {
			neg = s.s[j] == '-'
			j++
		}
		if j < len(s.s) && s.s[j] >= '0' && s.s[j] <= '9' {
			for j < len(s.s) && s.s[j] >= '0' && s.s[j] <= '9' {
				if exp < 1000 {
					exp = exp*10 + int(s.s[j]-'0')
				}
				j++
			}
			if neg {
				exp = -exp
			}
			s.i = j
		}
	}
	v := mant * math.Pow(10, float64(exp-scale))
	if s.s[start] == '-' {
		v = -v
	}
	if !finite(v) {
		return 0, false
	}
	return clampf(v), true
}
