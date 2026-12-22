package svg

import (
	"math"
	"strconv"
	"strings"

	"browser/css"
)

// Animation values: parsing, interpolation, addition and distance for the
// value types SMIL animates (numbers, lengths, number/point lists, colors,
// path data, transform parameters). Values that cannot be interpolated are
// strings and animate discretely.

type avKind uint8

const (
	avStr   avKind = iota // opaque string (discrete only)
	avNums                // numbers inside a fixed text template ("10px", "0,0 10,5", "1 2 3 4")
	avColor               // sRGB color, non-premultiplied, components 0..1
	avPath                // path data in absolute coordinates
)

type aval struct {
	kind avKind
	s    string
	nums []float64
	seps []string // avNums: len(nums)+1 text parts around the numbers
	cmds []byte   // avPath: absolute command letters
	col  [4]float64
}

// valueClass selects how attribute values are parsed.
type valueClass uint8

const (
	vcGeneric valueClass = iota
	vcPath
	vcString // never interpolated (href, class, enumerations...)
)

// absolute length units converted to px so that "1in" and "10" interpolate.
var absUnitPx = map[string]float64{
	"px": 1, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4, "pt": 4.0 / 3, "pc": 16, "q": 96 / 101.6,
}

const maxTemplateNums = 1 << 16

func parseAval(s string, vc valueClass) aval {
	s = strings.TrimSpace(s)
	switch vc {
	case vcString:
		return aval{kind: avStr, s: s}
	case vcPath:
		if p, ok := parsePathValue(s); ok {
			return p
		}
		return aval{kind: avStr, s: s}
	}
	// Colors first: "rgb(1,2,3)" and "red" must interpolate together.
	if s != "" && (s[0] < '0' || s[0] > '9') && s[0] != '-' && s[0] != '+' && s[0] != '.' {
		if c, ok := css.ParseColor(s); ok && !c.Current {
			return aval{kind: avColor, s: s, col: [4]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}}
		}
	}
	if v, ok := parseNumTemplate(s); ok {
		return v
	}
	return aval{kind: avStr, s: s}
}

// parseNumTemplate splits s into numbers and the text between them. It
// fails when s contains no number.
func parseNumTemplate(s string) (aval, bool) {
	v := aval{kind: avNums, s: s}
	var sep strings.Builder
	flushSep := func() {
		v.seps = append(v.seps, normSep(sep.String()))
		sep.Reset()
	}
	for i := 0; i < len(s); {
		c := s[i]
		startOK := i == 0 || !(isAlnum(s[i-1]) || s[i-1] == '#' || s[i-1] == '_' || s[i-1] == '.')
		if startOK && (c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')) {
			if n := numberLen(s, i); n > 0 {
				f, err := strconv.ParseFloat(s[i:i+n], 64)
				if err == nil || finite(f) {
					if len(v.nums) >= maxTemplateNums {
						return aval{}, false
					}
					flushSep()
					v.nums = append(v.nums, clampCoord(f))
					i += n
					continue
				}
			}
		}
		sep.WriteByte(c)
		i++
	}
	flushSep()
	if len(v.nums) == 0 {
		return aval{}, false
	}
	// A single number with an absolute unit becomes unitless px.
	if len(v.nums) == 1 && v.seps[0] == "" {
		if k, ok := absUnitPx[strings.ToLower(v.seps[1])]; ok {
			v.nums[0] *= k
			v.seps[1] = ""
		}
	}
	return v, true
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// normSep collapses whitespace/comma runs to a single space so "1,2" and
// "1 2" share a template.
func normSep(s string) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	sp := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isWsp(c) || c == ',' {
			sp = true
			continue
		}
		if sp && b.Len() > 0 {
			b.WriteByte(' ')
		}
		sp = false
		b.WriteByte(c)
	}
	if sp {
		if b.Len() == 0 {
			return " "
		}
		b.WriteByte(' ')
	}
	return strings.ToLower(b.String())
}

func compatible(a, b aval) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case avNums:
		if len(a.nums) != len(b.nums) || len(a.seps) != len(b.seps) {
			return false
		}
		for i := range a.seps {
			if strings.TrimSpace(a.seps[i]) != strings.TrimSpace(b.seps[i]) {
				return false
			}
		}
		return true
	case avPath:
		return string(a.cmds) == string(b.cmds) && len(a.nums) == len(b.nums)
	case avColor:
		return true
	}
	return a.s == b.s
}

func interpolable(a avKind) bool { return a != avStr }

// lerp interpolates compatible values.
func lerp(a, b aval, t float64) aval {
	if !compatible(a, b) || !interpolable(a.kind) {
		if t < 1 {
			return a
		}
		return b
	}
	out := a
	switch a.kind {
	case avColor:
		for i := range out.col {
			out.col[i] = a.col[i] + (b.col[i]-a.col[i])*t
		}
	default:
		out.nums = make([]float64, len(a.nums))
		for i := range a.nums {
			out.nums[i] = a.nums[i] + (b.nums[i]-a.nums[i])*t
		}
	}
	out.s = ""
	return out
}

// addv returns a + b (SMIL additive animation); incompatible values give b.
func addv(a, b aval) aval {
	if !compatible(a, b) || !interpolable(a.kind) {
		return b
	}
	out := a
	switch a.kind {
	case avColor:
		for i := range out.col {
			out.col[i] = a.col[i] + b.col[i]
		}
		// Alpha is not additive in practice (browsers keep the max).
		out.col[3] = math.Max(a.col[3], b.col[3])
	default:
		out.nums = make([]float64, len(a.nums))
		for i := range a.nums {
			out.nums[i] = clampCoord(a.nums[i] + b.nums[i])
		}
	}
	out.s = ""
	return out
}

// scalev returns a·k (for accumulate).
func scalev(a aval, k float64) aval {
	if !interpolable(a.kind) {
		return a
	}
	out := a
	switch a.kind {
	case avColor:
		for i := 0; i < 3; i++ {
			out.col[i] = a.col[i] * k
		}
	default:
		out.nums = make([]float64, len(a.nums))
		for i := range a.nums {
			out.nums[i] = clampCoord(a.nums[i] * k)
		}
	}
	out.s = ""
	return out
}

// zeroLike returns the additive identity of a's type (for by-animations).
func zeroLike(a aval) aval {
	switch a.kind {
	case avColor:
		return aval{kind: avColor}
	case avNums, avPath:
		z := a
		z.nums = make([]float64, len(a.nums))
		z.s = ""
		return z
	}
	return a
}

// dist is the paced-animation distance between compatible values.
func dist(a, b aval) (float64, bool) {
	if !compatible(a, b) {
		return 0, false
	}
	sum := 0.0
	switch a.kind {
	case avColor:
		for i := 0; i < 3; i++ {
			d := (a.col[i] - b.col[i]) * 255
			sum += d * d
		}
	case avNums:
		for i := range a.nums {
			d := a.nums[i] - b.nums[i]
			sum += d * d
		}
	default:
		return 0, false
	}
	return math.Sqrt(sum), true
}

// fmtNum formats a number without exponent noise.
func fmtNum(v float64) string {
	if !finite(v) {
		v = 0
	}
	v = clampCoord(v)
	if math.Abs(v) < 1e-9 {
		return "0"
	}
	s := strconv.FormatFloat(v, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" {
		return "0"
	}
	return s
}

func (a aval) String() string {
	switch a.kind {
	case avNums:
		if a.s != "" {
			return a.s
		}
		var b strings.Builder
		for i, n := range a.nums {
			b.WriteString(a.seps[i])
			b.WriteString(fmtNum(n))
		}
		b.WriteString(a.seps[len(a.nums)])
		return b.String()
	case avColor:
		c := func(v float64) int { return int(math.Round(clamp01(v) * 255)) }
		if a.col[3] >= 1 {
			return "rgb(" + strconv.Itoa(c(a.col[0])) + "," + strconv.Itoa(c(a.col[1])) + "," + strconv.Itoa(c(a.col[2])) + ")"
		}
		return "rgba(" + strconv.Itoa(c(a.col[0])) + "," + strconv.Itoa(c(a.col[1])) + "," + strconv.Itoa(c(a.col[2])) + "," + fmtNum(clamp01(a.col[3])) + ")"
	case avPath:
		if a.s != "" {
			return a.s
		}
		var b strings.Builder
		k := 0
		for _, c := range a.cmds {
			b.WriteByte(c)
			n := pathArgCount(c)
			for j := 0; j < n && k < len(a.nums); j++ {
				if j > 0 {
					b.WriteByte(' ')
				}
				v := a.nums[k]
				if c == 'A' && (j == 3 || j == 4) {
					if v != 0 {
						v = 1
					} else {
						v = 0
					}
				}
				b.WriteString(fmtNum(v))
				k++
			}
		}
		return b.String()
	}
	return a.s
}

func pathArgCount(c byte) int {
	switch c {
	case 'M', 'L', 'T':
		return 2
	case 'H', 'V':
		return 1
	case 'C':
		return 6
	case 'S', 'Q':
		return 4
	case 'A':
		return 7
	}
	return 0
}

const maxPathValueCmds = 1 << 16

// parsePathValue parses path data into absolute commands (H/V/S/T/A kept
// as such, coordinates made absolute) for interpolation. Parsing stops at
// the first error, keeping what came before (as rendering does).
func parsePathValue(d string) (aval, bool) {
	v := aval{kind: avPath, s: strings.TrimSpace(d)}
	p := scanner{s: d}
	var cx, cy, sx, sy float64
	var cmd byte
	first := true
	for {
		p.skipWsp()
		if p.eof() {
			break
		}
		c := p.peek()
		if isCmd(c) {
			cmd = c
			p.i++
		} else if cmd == 0 || cmd == 'z' || cmd == 'Z' {
			break
		} else if cmd == 'M' {
			cmd = 'L'
		} else if cmd == 'm' {
			cmd = 'l'
		}
		if first && cmd != 'M' && cmd != 'm' {
			return v, false
		}
		first = false
		if len(v.cmds) >= maxPathValueCmds {
			break
		}
		up := cmd &^ 0x20
		rel := cmd != up
		n := pathArgCount(up)
		args := make([]float64, 0, 7)
		ok := true
		for j := 0; j < n; j++ {
			if j > 0 {
				p.sep()
			} else {
				p.skipWsp()
			}
			if up == 'A' && (j == 3 || j == 4) {
				f, fok := p.flag()
				if !fok {
					ok = false
					break
				}
				if f {
					args = append(args, 1)
				} else {
					args = append(args, 0)
				}
				continue
			}
			num, nok := p.number()
			if !nok {
				ok = false
				break
			}
			args = append(args, num)
		}
		if !ok {
			break
		}
		if up != 'Z' {
			p.sep()
		}
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = cx, cy
		}
		switch up {
		case 'M':
			args[0] += ox
			args[1] += oy
			cx, cy = args[0], args[1]
			sx, sy = cx, cy
		case 'L', 'T':
			args[0] += ox
			args[1] += oy
			cx, cy = args[0], args[1]
		case 'H':
			args[0] += ox
			cx = args[0]
		case 'V':
			if rel {
				args[0] += cy
			}
			cy = args[0]
		case 'C':
			for j := 0; j < 6; j += 2 {
				args[j] += ox
				args[j+1] += oy
			}
			cx, cy = args[4], args[5]
		case 'S', 'Q':
			for j := 0; j < 4; j += 2 {
				args[j] += ox
				args[j+1] += oy
			}
			cx, cy = args[2], args[3]
		case 'A':
			args[5] += ox
			args[6] += oy
			cx, cy = args[5], args[6]
		case 'Z':
			cx, cy = sx, sy
		}
		v.cmds = append(v.cmds, up)
		v.nums = append(v.nums, args...)
	}
	return v, len(v.cmds) > 0
}
