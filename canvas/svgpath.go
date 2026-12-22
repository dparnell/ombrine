package canvas

import (
	"strconv"

	"browser/gfx"
	"browser/internal/geom"
)

// parseSVGPath parses SVG path data into p, stopping at the first error
// (SVG 2 "render up to the error" semantics). Allocation is bounded by
// maxPathPoints.
func parseSVGPath(d string, p *gfx.Path) {
	s := svgScanner{s: d}
	var cur, start, lastCtrl geom.Point
	var lastCmd byte
	haveCur := false
	for {
		s.skipWS()
		if s.eof() || len(p.Points()) > maxPathPoints {
			return
		}
		cmd := s.s[s.i]
		if isSVGCommand(cmd) {
			s.i++
		} else if lastCmd != 0 && lastCmd != 'Z' && lastCmd != 'z' && s.numberStart() {
			// implicit repetition; after M/m it is L/l
			cmd = lastCmd
			if cmd == 'M' {
				cmd = 'L'
			} else if cmd == 'm' {
				cmd = 'l'
			}
		} else {
			return
		}
		if !haveCur && cmd != 'M' && cmd != 'm' {
			return // path data must begin with moveto
		}
		rel := cmd >= 'a'
		base := geom.Point{}
		if rel {
			base = cur
		}
		up := cmd &^ 0x20 // upper-case
		switch up {
		case 'Z':
			p.Close()
			cur = start
			lastCtrl = cur
		case 'M':
			x, y, ok := s.pair()
			if !ok {
				return
			}
			cur = geom.Point{X: base.X + x, Y: base.Y + y}
			if !haveCur {
				cur = geom.Point{X: x, Y: y} // a leading m is absolute
			}
			p.MoveTo(cur.X, cur.Y)
			start, haveCur = cur, true
			lastCtrl = cur
		case 'L':
			x, y, ok := s.pair()
			if !ok {
				return
			}
			cur = geom.Point{X: base.X + x, Y: base.Y + y}
			p.LineTo(cur.X, cur.Y)
			lastCtrl = cur
		case 'H':
			x, ok := s.num()
			if !ok {
				return
			}
			if rel {
				cur.X += x
			} else {
				cur.X = x
			}
			p.LineTo(cur.X, cur.Y)
			lastCtrl = cur
		case 'V':
			y, ok := s.num()
			if !ok {
				return
			}
			if rel {
				cur.Y += y
			} else {
				cur.Y = y
			}
			p.LineTo(cur.X, cur.Y)
			lastCtrl = cur
		case 'C', 'S':
			var c1 geom.Point
			if up == 'C' {
				x1, y1, ok := s.pair()
				if !ok {
					return
				}
				c1 = geom.Point{X: base.X + x1, Y: base.Y + y1}
			} else {
				c1 = cur
				if l := lastCmd &^ 0x20; l == 'C' || l == 'S' {
					c1 = geom.Point{X: 2*cur.X - lastCtrl.X, Y: 2*cur.Y - lastCtrl.Y}
				}
			}
			x2, y2, ok := s.pair()
			if !ok {
				return
			}
			x, y, ok := s.pair()
			if !ok {
				return
			}
			c2 := geom.Point{X: base.X + x2, Y: base.Y + y2}
			cur = geom.Point{X: base.X + x, Y: base.Y + y}
			p.CubicTo(c1.X, c1.Y, c2.X, c2.Y, cur.X, cur.Y)
			lastCtrl = c2
		case 'Q', 'T':
			var c1 geom.Point
			if up == 'Q' {
				x1, y1, ok := s.pair()
				if !ok {
					return
				}
				c1 = geom.Point{X: base.X + x1, Y: base.Y + y1}
			} else {
				c1 = cur
				if l := lastCmd &^ 0x20; l == 'Q' || l == 'T' {
					c1 = geom.Point{X: 2*cur.X - lastCtrl.X, Y: 2*cur.Y - lastCtrl.Y}
				}
			}
			x, y, ok := s.pair()
			if !ok {
				return
			}
			cur = geom.Point{X: base.X + x, Y: base.Y + y}
			p.QuadTo(c1.X, c1.Y, cur.X, cur.Y)
			lastCtrl = c1
		case 'A':
			rx, ok1 := s.num()
			ry, ok2 := s.num()
			rot, ok3 := s.num()
			large, ok4 := s.flag()
			sweep, ok5 := s.flag()
			x, y, ok6 := s.pair()
			if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
				return
			}
			cur = geom.Point{X: base.X + x, Y: base.Y + y}
			p.ArcToSVG(rx, ry, rot, large, sweep, cur.X, cur.Y)
			lastCtrl = cur
		}
		lastCmd = cmd
	}
}

func isSVGCommand(c byte) bool {
	switch c {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}

type svgScanner struct {
	s string
	i int
}

func (s *svgScanner) eof() bool { return s.i >= len(s.s) }

func (s *svgScanner) skipWS() {
	for s.i < len(s.s) {
		switch s.s[s.i] {
		case ' ', '\t', '\n', '\r', '\f':
			s.i++
		default:
			return
		}
	}
}

// skipSep skips whitespace and at most one comma.
func (s *svgScanner) skipSep() {
	s.skipWS()
	if s.i < len(s.s) && s.s[s.i] == ',' {
		s.i++
		s.skipWS()
	}
}

func (s *svgScanner) numberStart() bool {
	if s.eof() {
		return false
	}
	c := s.s[s.i]
	return c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9')
}

func (s *svgScanner) num() (float64, bool) {
	s.skipWS()
	st := s.i
	if s.i < len(s.s) && (s.s[s.i] == '+' || s.s[s.i] == '-') {
		s.i++
	}
	digits := 0
	for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
		s.i++
		digits++
	}
	if s.i < len(s.s) && s.s[s.i] == '.' {
		s.i++
		for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
			s.i++
			digits++
		}
	}
	if digits == 0 {
		s.i = st
		return 0, false
	}
	if s.i < len(s.s) && (s.s[s.i] == 'e' || s.s[s.i] == 'E') {
		j := s.i + 1
		if j < len(s.s) && (s.s[j] == '+' || s.s[j] == '-') {
			j++
		}
		k := j
		for k < len(s.s) && s.s[k] >= '0' && s.s[k] <= '9' {
			k++
		}
		if k > j {
			s.i = k
		}
	}
	// Syntax errors are impossible here; range errors give ±Inf (rejected
	// below) or 0 (underflow, fine).
	v, _ := strconv.ParseFloat(s.s[st:s.i], 64)
	s.skipSep()
	return v, allFinite(v)
}

func (s *svgScanner) pair() (float64, float64, bool) {
	x, ok := s.num()
	if !ok {
		return 0, 0, false
	}
	y, ok := s.num()
	return x, y, ok
}

func (s *svgScanner) flag() (bool, bool) {
	s.skipWS()
	if s.eof() {
		return false, false
	}
	c := s.s[s.i]
	if c != '0' && c != '1' {
		return false, false
	}
	s.i++
	s.skipSep()
	return c == '1', true
}
