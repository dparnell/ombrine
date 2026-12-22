package css

import (
	"math"
	"strconv"
	"strings"
)

// Color is a computed sRGB color (non-premultiplied, 8 bits per channel).
// When Current is true the value is the keyword currentcolor; after style
// computation R,G,B,A hold the element's resolved color.
type Color struct {
	R, G, B, A uint8
	Current    bool
}

// Common colors.
var (
	Transparent  = Color{}
	Black        = Color{0, 0, 0, 255, false}
	White        = Color{255, 255, 255, 255, false}
	CurrentColor = Color{Current: true}
)

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{r, g, b, 255, false} }

// RGBA implements image/color.Color (premultiplied 16-bit channels).
func (c Color) RGBA() (r, g, b, a uint32) {
	a = uint32(c.A)
	a |= a << 8
	r = uint32(c.R)
	r |= r << 8
	r = r * a / 0xffff
	g = uint32(c.G)
	g |= g << 8
	g = g * a / 0xffff
	b = uint32(c.B)
	b |= b << 8
	b = b * a / 0xffff
	return
}

// IsTransparent reports whether alpha is zero.
func (c Color) IsTransparent() bool { return c.A == 0 }

// Opacity returns alpha in [0,1].
func (c Color) Opacity() float64 { return float64(c.A) / 255 }

// String serializes as rgb()/rgba() per CSSOM.
func (c Color) String() string {
	if c.A == 255 {
		return "rgb(" + strconv.Itoa(int(c.R)) + ", " + strconv.Itoa(int(c.G)) + ", " + strconv.Itoa(int(c.B)) + ")"
	}
	return "rgba(" + strconv.Itoa(int(c.R)) + ", " + strconv.Itoa(int(c.G)) + ", " + strconv.Itoa(int(c.B)) + ", " + formatAlpha(c.A) + ")"
}

func formatAlpha(a uint8) string {
	// shortest of 2 decimals that maps back to the same byte, else 3 decimals
	v := float64(a) / 255
	r2 := math.Round(v*100) / 100
	if uint8(math.Round(r2*255)) == a {
		return FormatNumber(r2)
	}
	return FormatNumber(math.Round(v*1000) / 1000)
}

// rgbaF is a float sRGB color (channels nominally 0..1, may be NaN for
// "none" components during interpolation).
type rgbaF struct{ r, g, b, a float64 }

func (f rgbaF) toColor() Color {
	cl := func(x float64) uint8 {
		if math.IsNaN(x) {
			x = 0
		}
		x = math.Round(x * 255)
		if x < 0 {
			return 0
		}
		if x > 255 {
			return 255
		}
		return uint8(x)
	}
	return Color{cl(f.r), cl(f.g), cl(f.b), cl(f.a), false}
}

func (c Color) toF() rgbaF {
	return rgbaF{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
}

// ---------------------------------------------------------------------------
// specified colors

type specColorKind uint8

const (
	scLiteral specColorKind = iota
	scCurrent
	scMix
	scLightDark
	scSystem
)

// specColor is a specified color that may depend on currentcolor or the
// color scheme and is resolved at computed-value time.
type specColor struct {
	kind   specColorKind
	f      rgbaF // literal
	system string
	// color-mix
	space  string
	hue    string
	a, b   *specColor
	pa, pb float64 // NaN when omitted
}

func (s *specColor) resolve(current Color, dark bool) Color {
	return s.resolveF(current.toF(), dark).toColor()
}

func (s *specColor) resolveF(current rgbaF, dark bool) rgbaF {
	if s == nil {
		return rgbaF{}
	}
	switch s.kind {
	case scCurrent:
		return current
	case scLightDark:
		if dark {
			return s.b.resolveF(current, dark)
		}
		return s.a.resolveF(current, dark)
	case scSystem:
		m := systemColors
		if dark {
			if v, ok := darkSystemColors[s.system]; ok {
				return hexF(v)
			}
		}
		return hexF(m[s.system])
	case scMix:
		return mixColors(s.space, s.hue, s.a.resolveF(current, dark), s.b.resolveF(current, dark), s.pa, s.pb)
	}
	return s.f
}

func (s *specColor) isLiteral() bool { return s.kind == scLiteral }

func hexF(v uint32) rgbaF {
	return rgbaF{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, 1}
}

// ParseColor parses a CSS color string (no currentcolor/system-dependent
// result: those resolve against black / light scheme).
func ParseColor(s string) (Color, bool) {
	cvs := trimWS(ParseComponentValues(s))
	if len(cvs) != 1 {
		return Color{}, false
	}
	sc, ok := parseColorCV(&cvs[0])
	if !ok {
		return Color{}, false
	}
	if sc.kind == scCurrent {
		return CurrentColor, true
	}
	return sc.resolve(Black, false), true
}

func parseColorCV(c *ComponentValue) (*specColor, bool) {
	return parseColorDepth(c, 0)
}

const maxColorDepth = 16

func parseColorDepth(c *ComponentValue, depth int) (*specColor, bool) {
	if c == nil || depth > maxColorDepth {
		return nil, false
	}
	switch c.Type {
	case IdentToken:
		name := asciiLower(c.Value)
		if v, ok := namedColors[name]; ok {
			return &specColor{f: hexF(v)}, true
		}
		switch name {
		case "transparent":
			return &specColor{}, true
		case "currentcolor":
			return &specColor{kind: scCurrent}, true
		}
		if _, ok := systemColors[name]; ok {
			return &specColor{kind: scSystem, system: name}, true
		}
		return nil, false
	case HashToken:
		f, ok := parseHexColor(c.Value)
		if !ok {
			return nil, false
		}
		return &specColor{f: f}, true
	case FunctionToken:
		return parseColorFunction(c, depth)
	}
	return nil, false
}

func parseHexColor(h string) (rgbaF, bool) {
	for _, r := range h {
		if !isHex(r) {
			return rgbaF{}, false
		}
	}
	d := func(i int) float64 { return float64(hexVal(rune(h[i]))) }
	switch len(h) {
	case 3:
		return rgbaF{d(0) * 17 / 255, d(1) * 17 / 255, d(2) * 17 / 255, 1}, true
	case 4:
		return rgbaF{d(0) * 17 / 255, d(1) * 17 / 255, d(2) * 17 / 255, d(3) * 17 / 255}, true
	case 6:
		return rgbaF{(d(0)*16 + d(1)) / 255, (d(2)*16 + d(3)) / 255, (d(4)*16 + d(5)) / 255, 1}, true
	case 8:
		return rgbaF{(d(0)*16 + d(1)) / 255, (d(2)*16 + d(3)) / 255, (d(4)*16 + d(5)) / 255, (d(6)*16 + d(7)) / 255}, true
	}
	return rgbaF{}, false
}

// channel kinds for modern syntax parsing
type chanArg struct {
	val     float64
	isPct   bool
	isNone  bool
	isAngle bool
	ok      bool
}

func readChannel(c *ComponentValue, vars map[string]float64) chanArg {
	if c == nil {
		return chanArg{}
	}
	switch c.Type {
	case NumberToken:
		return chanArg{val: c.Num, ok: true}
	case PercentageToken:
		return chanArg{val: c.Num, isPct: true, ok: true}
	case DimensionToken:
		u, ok := unitNames[asciiLower(c.Unit)]
		if ok && u.cat() == catAngle {
			f, _ := canonicalFactor(u)
			return chanArg{val: c.Num * f, isAngle: true, ok: true}
		}
	case IdentToken:
		n := asciiLower(c.Value)
		if n == "none" {
			return chanArg{isNone: true, ok: true}
		}
		if vars != nil {
			if v, ok := vars[n]; ok {
				return chanArg{val: v, ok: true}
			}
		}
	case FunctionToken:
		if isMathFunction(c.Value) {
			n, cat, ok := parseCalcFunc(c, vars)
			if !ok {
				return chanArg{}
			}
			var lc lengthCtx
			s := n.simplify(&lc)
			if s.Op != CalcValue {
				return chanArg{}
			}
			switch cat {
			case catNumber:
				return chanArg{val: nanTo0(s.Value), ok: true}
			case catPercent:
				return chanArg{val: nanTo0(s.Value), isPct: true, ok: true}
			case catAngle:
				return chanArg{val: nanTo0(s.Value), isAngle: true, ok: true}
			}
		}
	}
	return chanArg{}
}

// colorArgs splits function arguments into channels and alpha, detecting
// legacy comma syntax. Returns channels, alpha (nil when absent), legacy.
func colorArgs(v []ComponentValue) (chans []*ComponentValue, alpha *ComponentValue, legacy bool, ok bool) {
	v = trimWS(v)
	hasComma := false
	for _, c := range v {
		if c.Type == CommaToken {
			hasComma = true
			break
		}
	}
	if hasComma {
		parts := splitCommas(v)
		for _, p := range parts {
			p = trimWS(p)
			if len(p) != 1 {
				return nil, nil, false, false
			}
			cv := p[0]
			chans = append(chans, &cv)
		}
		if len(chans) == 4 {
			alpha = chans[3]
			chans = chans[:3]
		}
		if len(chans) != 3 {
			return nil, nil, false, false
		}
		return chans, alpha, true, true
	}
	slash := false
	for i := range v {
		c := &v[i]
		if c.Type == WhitespaceToken {
			continue
		}
		if c.Delim('/') {
			if slash {
				return nil, nil, false, false
			}
			slash = true
			continue
		}
		if slash {
			if alpha != nil {
				return nil, nil, false, false
			}
			alpha = c
			continue
		}
		chans = append(chans, c)
	}
	if slash && alpha == nil {
		return nil, nil, false, false
	}
	return chans, alpha, false, true
}

func alphaValue(c *ComponentValue, vars map[string]float64) (float64, bool) {
	if c == nil {
		if vars != nil {
			if a, ok := vars["alpha"]; ok {
				return a, true
			}
		}
		return 1, true
	}
	ch := readChannel(c, vars)
	if !ch.ok || ch.isAngle {
		return 0, false
	}
	if ch.isNone {
		return 0, true
	}
	if ch.isPct {
		return clamp01(ch.val / 100), true
	}
	return clamp01(ch.val), true
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Max(0, math.Min(1, v))
}

func parseColorFunction(c *ComponentValue, depth int) (*specColor, bool) {
	name := asciiLower(c.Value)
	switch name {
	case "color-mix":
		return parseColorMix(c, depth)
	case "light-dark":
		parts := splitCommas(c.Children)
		if len(parts) != 2 {
			return nil, false
		}
		var cs [2]*specColor
		for i, p := range parts {
			p = trimWS(p)
			if len(p) != 1 {
				return nil, false
			}
			sc, ok := parseColorDepth(&p[0], depth+1)
			if !ok {
				return nil, false
			}
			cs[i] = sc
		}
		return &specColor{kind: scLightDark, a: cs[0], b: cs[1]}, true
	case "rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch", "color":
	default:
		return nil, false
	}
	args := c.Children
	var vars map[string]float64
	// relative color syntax: fn(from <color> ...)
	{
		t := trimWS(args)
		if len(t) > 0 && t[0].Type == IdentToken && strings.EqualFold(t[0].Value, "from") {
			cur := newCur(t[1:])
			oc := cur.next()
			origin, ok := parseColorDepth(oc, depth+1)
			if !ok || origin.kind != scLiteral && origin.kind != scSystem {
				return nil, false
			}
			of := origin.resolveF(rgbaF{0, 0, 0, 1}, false)
			args = cur.rest()
			if name == "color" {
				cs := newCur(args)
				sp, ok := cs.ident()
				if !ok {
					return nil, false
				}
				vars = relativeVars("color:"+sp, of)
				if vars == nil {
					return nil, false
				}
				// keep the space ident at the front
				args = append([]ComponentValue{{Token: Token{Type: IdentToken, Value: sp}}, {Token: Token{Type: WhitespaceToken}}}, cs.rest()...)
			} else {
				vars = relativeVars(name, of)
			}
		}
	}
	if name == "color" {
		return parseColorSpaceFunc(args, vars)
	}
	chans, alpha, legacy, ok := colorArgs(args)
	if !ok || len(chans) != 3 {
		return nil, false
	}
	if legacy && vars != nil {
		return nil, false
	}
	a, ok := alphaValue(alpha, vars)
	if !ok {
		return nil, false
	}
	var ch [3]chanArg
	for i := range chans {
		ch[i] = readChannel(chans[i], vars)
		if !ch[i].ok {
			return nil, false
		}
		if legacy && ch[i].isNone {
			return nil, false
		}
	}
	v := func(i int) float64 {
		if ch[i].isNone {
			return 0
		}
		return ch[i].val
	}
	switch name {
	case "rgb", "rgba":
		if legacy && (ch[0].isPct != ch[1].isPct || ch[1].isPct != ch[2].isPct) {
			return nil, false
		}
		var out [3]float64
		for i := 0; i < 3; i++ {
			if ch[i].isAngle {
				return nil, false
			}
			x := v(i)
			if ch[i].isPct {
				x = x * 255 / 100
			}
			out[i] = math.Max(0, math.Min(255, x)) / 255
		}
		return &specColor{f: rgbaF{out[0], out[1], out[2], a}}, true
	case "hsl", "hsla":
		if ch[1].isAngle || ch[2].isAngle || ch[0].isPct {
			return nil, false
		}
		if legacy && (!ch[1].isPct || !ch[2].isPct) {
			return nil, false
		}
		r, g, b := hslToRGB(v(0), math.Max(0, v(1))/100, v(2)/100)
		return &specColor{f: rgbaF{clamp01(r), clamp01(g), clamp01(b), a}}, true
	case "hwb":
		if legacy || ch[1].isAngle || ch[2].isAngle || ch[0].isPct {
			return nil, false
		}
		r, g, b := hwbToRGB(v(0), v(1)/100, v(2)/100)
		return &specColor{f: rgbaF{clamp01(r), clamp01(g), clamp01(b), a}}, true
	case "lab", "oklab", "lch", "oklch":
		if legacy {
			return nil, false
		}
		L := v(0)
		scaleL, scaleAB := 1.0, 125.0
		if name == "oklab" || name == "oklch" {
			scaleL, scaleAB = 0.01, 0.4
		}
		if name == "lch" {
			scaleAB = 150
		}
		if ch[0].isAngle || ch[1].isAngle {
			return nil, false
		}
		if ch[0].isPct {
			L = v(0) * scaleL
			if name == "lab" || name == "lch" {
				L = v(0)
			}
		}
		b1 := v(1)
		if ch[1].isPct {
			b1 = v(1) / 100 * scaleAB
		}
		var x, y, z float64
		if name == "lab" || name == "oklab" {
			if ch[2].isAngle {
				return nil, false
			}
			b2 := v(2)
			if ch[2].isPct {
				b2 = v(2) / 100 * scaleAB
			}
			x, y, z = L, b1, b2
		} else {
			if ch[2].isPct {
				return nil, false
			}
			C := math.Max(0, b1)
			h := v(2) * math.Pi / 180
			x, y, z = L, C*math.Cos(h), C*math.Sin(h)
		}
		var r, g, b float64
		if name == "lab" || name == "lch" {
			if x < 0 {
				x = 0
			}
			r, g, b = labToSRGB(x, y, z)
		} else {
			if x < 0 {
				x = 0
			}
			r, g, b = oklabToSRGB(x, y, z)
		}
		return &specColor{f: rgbaF{clamp01(r), clamp01(g), clamp01(b), a}}, true
	}
	return nil, false
}

func parseColorSpaceFunc(args []ComponentValue, vars map[string]float64) (*specColor, bool) {
	chans, alpha, legacy, ok := colorArgs(args)
	if !ok || legacy || len(chans) != 4 || chans[0].Type != IdentToken {
		return nil, false
	}
	space := asciiLower(chans[0].Value)
	if _, ok := rgbSpaces[space]; !ok && space != "xyz" && space != "xyz-d50" && space != "xyz-d65" {
		return nil, false
	}
	a, ok := alphaValue(alpha, vars)
	if !ok {
		return nil, false
	}
	var c [3]float64
	for i := 0; i < 3; i++ {
		ch := readChannel(chans[i+1], vars)
		if !ok || !ch.ok || ch.isAngle {
			return nil, false
		}
		if ch.isNone {
			continue
		}
		c[i] = ch.val
		if ch.isPct {
			c[i] = ch.val / 100
		}
	}
	if space == "srgb" { // avoid round-trip error
		return &specColor{f: rgbaF{clamp01(c[0]), clamp01(c[1]), clamp01(c[2]), a}}, true
	}
	x, y, z := spaceToXYZ65(space, c)
	r, g, b := xyz65ToSRGB(x, y, z)
	return &specColor{f: rgbaF{clamp01(r), clamp01(g), clamp01(b), a}}, true
}

// relativeVars returns channel keyword values of origin in the function's
// space for relative color syntax.
func relativeVars(fn string, o rgbaF) map[string]float64 {
	m := map[string]float64{"alpha": o.a}
	switch fn {
	case "rgb", "rgba":
		m["r"], m["g"], m["b"] = o.r*255, o.g*255, o.b*255
	case "hsl", "hsla":
		h, s, l := rgbToHSL(o.r, o.g, o.b)
		m["h"], m["s"], m["l"] = h, s*100, l*100
	case "hwb":
		h, w, b := rgbToHWB(o.r, o.g, o.b)
		m["h"], m["w"], m["b"] = h, w*100, b*100
	case "lab", "lch":
		L, a, b := srgbToLab(o.r, o.g, o.b)
		if fn == "lab" {
			m["l"], m["a"], m["b"] = L, a, b
		} else {
			m["l"], m["c"], m["h"] = L, math.Hypot(a, b), hueDeg(math.Atan2(b, a))
		}
	case "oklab", "oklch":
		L, a, b := srgbToOklab(o.r, o.g, o.b)
		if fn == "oklab" {
			m["l"], m["a"], m["b"] = L, a, b
		} else {
			m["l"], m["c"], m["h"] = L, math.Hypot(a, b), hueDeg(math.Atan2(b, a))
		}
	default:
		if strings.HasPrefix(fn, "color:") {
			sp := fn[6:]
			x, y, z := srgbToXYZ65(o.r, o.g, o.b)
			c := xyz65ToSpace(sp, x, y, z)
			if strings.HasPrefix(sp, "xyz") {
				m["x"], m["y"], m["z"] = c[0], c[1], c[2]
			} else if _, ok := rgbSpaces[sp]; ok {
				m["r"], m["g"], m["b"] = c[0], c[1], c[2]
			} else {
				return nil
			}
		}
	}
	return m
}

func hueDeg(rad float64) float64 {
	d := rad * 180 / math.Pi
	if d < 0 {
		d += 360
	}
	return d
}

func parseColorMix(c *ComponentValue, depth int) (*specColor, bool) {
	parts := splitCommas(c.Children)
	if len(parts) != 3 {
		return nil, false
	}
	// "in <space> [<hue-method> hue]?"
	cur := newCur(parts[0])
	if _, ok := cur.keyword("in"); !ok {
		return nil, false
	}
	space, ok := cur.ident()
	if !ok {
		return nil, false
	}
	if !validMixSpace(space) {
		return nil, false
	}
	hue := "shorter"
	if !cur.done() {
		h, ok := cur.keyword("shorter", "longer", "increasing", "decreasing")
		if !ok || !isPolarSpace(space) {
			return nil, false
		}
		if _, ok := cur.keyword("hue"); !ok {
			return nil, false
		}
		hue = h
	}
	if !cur.done() {
		return nil, false
	}
	m := &specColor{kind: scMix, space: space, hue: hue, pa: math.NaN(), pb: math.NaN()}
	for i := 1; i <= 2; i++ {
		var col *specColor
		pct := math.NaN()
		pc := newCur(parts[i])
		for !pc.done() {
			x := pc.next()
			if x.Type == PercentageToken || (x.Type == FunctionToken && isMathFunction(x.Value)) {
				if !math.IsNaN(pct) {
					return nil, false
				}
				if x.Type == PercentageToken {
					pct = x.Num
				} else {
					l, ok := parseLengthCV(x, fPct)
					if !ok || l.Unit != UnitPercent {
						return nil, false
					}
					pct = l.Value
				}
				if pct < 0 || pct > 100 {
					return nil, false
				}
				continue
			}
			if col != nil {
				return nil, false
			}
			sc, ok := parseColorDepth(x, depth+1)
			if !ok {
				return nil, false
			}
			col = sc
		}
		if col == nil {
			return nil, false
		}
		if i == 1 {
			m.a, m.pa = col, pct
		} else {
			m.b, m.pb = col, pct
		}
	}
	if !math.IsNaN(m.pa) && !math.IsNaN(m.pb) && m.pa+m.pb == 0 {
		return nil, false
	}
	if m.a.kind == scLiteral && m.b.kind == scLiteral {
		return &specColor{f: mixColors(space, hue, m.a.f, m.b.f, m.pa, m.pb)}, true
	}
	return m, true
}

func validMixSpace(s string) bool {
	switch s {
	case "srgb", "srgb-linear", "display-p3", "a98-rgb", "prophoto-rgb", "rec2020",
		"lab", "oklab", "xyz", "xyz-d50", "xyz-d65", "hsl", "hwb", "lch", "oklch":
		return true
	}
	return false
}

func isPolarSpace(s string) bool { return s == "hsl" || s == "hwb" || s == "lch" || s == "oklch" }

// mixColors implements color-mix() interpolation with premultiplied alpha.
func mixColors(space, hueMethod string, c1, c2 rgbaF, p1, p2 float64) rgbaF {
	switch {
	case math.IsNaN(p1) && math.IsNaN(p2):
		p1, p2 = 50, 50
	case math.IsNaN(p1):
		p1 = 100 - p2
	case math.IsNaN(p2):
		p2 = 100 - p1
	}
	sum := p1 + p2
	if sum <= 0 {
		return rgbaF{}
	}
	alphaMult := 1.0
	if sum < 100 {
		alphaMult = sum / 100
	}
	t := p2 / sum
	a := toSpace(space, c1)
	b := toSpace(space, c2)
	res := interpolateInSpace(space, hueMethod, a, b, c1.a, c2.a, t)
	out := fromSpace(space, res[:3])
	out.a = res[3] * alphaMult
	return rgbaF{clamp01(out.r), clamp01(out.g), clamp01(out.b), clamp01(out.a)}
}

// interpolateInSpace interpolates [c0,c1,c2] coordinates with alpha
// premultiplication; returns [c0,c1,c2,alpha].
func interpolateInSpace(space, hueMethod string, a, b [3]float64, aa, ba, t float64) [4]float64 {
	hueIdx := -1
	switch space {
	case "hsl", "hwb":
		hueIdx = 0
	case "lch", "oklch":
		hueIdx = 2
	}
	alpha := aa + (ba-aa)*t
	var out [4]float64
	for i := 0; i < 3; i++ {
		x, y := a[i], b[i]
		if math.IsNaN(x) && math.IsNaN(y) {
			out[i] = 0
			continue
		}
		if math.IsNaN(x) {
			x = y
		}
		if math.IsNaN(y) {
			y = x
		}
		if i == hueIdx {
			x, y = fixupHue(x, y, hueMethod)
			out[i] = x + (y-x)*t
			continue
		}
		// premultiply
		px, py := x*aa, y*ba
		v := px + (py-px)*t
		if alpha != 0 {
			v /= alpha
		}
		out[i] = v
	}
	out[3] = alpha
	return out
}

func fixupHue(a, b float64, method string) (float64, float64) {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	b = math.Mod(b, 360)
	if b < 0 {
		b += 360
	}
	d := b - a
	switch method {
	case "longer":
		if d > 0 && d < 180 {
			a += 360
		} else if d > -180 && d <= 0 {
			b += 360
		}
	case "increasing":
		if d < 0 {
			b += 360
		}
	case "decreasing":
		if d > 0 {
			a += 360
		}
	default: // shorter
		if d > 180 {
			a += 360
		} else if d < -180 {
			b += 360
		}
	}
	return a, b
}

// toSpace converts sRGB to coordinates in the named space. Achromatic hues
// become NaN (missing) as per CSS Color 4.
func toSpace(space string, c rgbaF) [3]float64 {
	switch space {
	case "srgb":
		return [3]float64{c.r, c.g, c.b}
	case "hsl":
		h, s, l := rgbToHSL(c.r, c.g, c.b)
		if s == 0 {
			h = math.NaN()
		}
		return [3]float64{h, s, l}
	case "hwb":
		h, w, b := rgbToHWB(c.r, c.g, c.b)
		if w+b >= 1 {
			h = math.NaN()
		}
		return [3]float64{h, w, b}
	case "lab":
		L, a, b := srgbToLab(c.r, c.g, c.b)
		return [3]float64{L, a, b}
	case "lch":
		L, a, b := srgbToLab(c.r, c.g, c.b)
		C := math.Hypot(a, b)
		h := hueDeg(math.Atan2(b, a))
		if C < 1e-4 {
			h = math.NaN()
		}
		return [3]float64{L, C, h}
	case "oklab":
		L, a, b := srgbToOklab(c.r, c.g, c.b)
		return [3]float64{L, a, b}
	case "oklch":
		L, a, b := srgbToOklab(c.r, c.g, c.b)
		C := math.Hypot(a, b)
		h := hueDeg(math.Atan2(b, a))
		if C < 1e-6 {
			h = math.NaN()
		}
		return [3]float64{L, C, h}
	}
	x, y, z := srgbToXYZ65(c.r, c.g, c.b)
	return xyz65ToSpace(space, x, y, z)
}

func fromSpace(space string, v []float64) rgbaF {
	g := func(i int) float64 {
		if math.IsNaN(v[i]) {
			return 0
		}
		return v[i]
	}
	var r, gg, b float64
	switch space {
	case "srgb":
		r, gg, b = g(0), g(1), g(2)
	case "hsl":
		r, gg, b = hslToRGB(g(0), g(1), g(2))
	case "hwb":
		r, gg, b = hwbToRGB(g(0), g(1), g(2))
	case "lab":
		r, gg, b = labToSRGB(g(0), g(1), g(2))
	case "lch":
		h := g(2) * math.Pi / 180
		r, gg, b = labToSRGB(g(0), g(1)*math.Cos(h), g(1)*math.Sin(h))
	case "oklab":
		r, gg, b = oklabToSRGB(g(0), g(1), g(2))
	case "oklch":
		h := g(2) * math.Pi / 180
		r, gg, b = oklabToSRGB(g(0), g(1)*math.Cos(h), g(1)*math.Sin(h))
	default:
		x, y, z := spaceToXYZ65(space, [3]float64{g(0), g(1), g(2)})
		r, gg, b = xyz65ToSRGB(x, y, z)
	}
	return rgbaF{r, gg, b, 1}
}

// ---------------------------------------------------------------------------
// color space math

func hslToRGB(h, s, l float64) (float64, float64, float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	f := func(n float64) float64 {
		k := math.Mod(n+h/30, 12)
		a := s * math.Min(l, 1-l)
		return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
	}
	return f(0), f(8), f(4)
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	d := mx - mn
	if d != 0 {
		if l == 0 || l == 1 {
			s = 0
		} else {
			s = (mx - l) / math.Min(l, 1-l)
		}
		switch mx {
		case r:
			h = (g-b)/d + 0
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h *= 60
	}
	return
}

func hwbToRGB(h, w, bl float64) (float64, float64, float64) {
	if w+bl >= 1 {
		g := w / (w + bl)
		return g, g, g
	}
	r, g, b := hslToRGB(h, 1, 0.5)
	k := 1 - w - bl
	return r*k + w, g*k + w, b*k + w
}

func rgbToHWB(r, g, b float64) (h, w, bl float64) {
	h, _, _ = rgbToHSL(r, g, b)
	w = math.Min(r, math.Min(g, b))
	bl = 1 - math.Max(r, math.Max(g, b))
	return
}

func srgbToLinear(c float64) float64 {
	a := math.Abs(c)
	if a <= 0.04045 {
		return c / 12.92
	}
	return math.Copysign(math.Pow((a+0.055)/1.055, 2.4), c)
}

func linearToSRGB(c float64) float64 {
	a := math.Abs(c)
	if a <= 0.0031308 {
		return c * 12.92
	}
	return math.Copysign(1.055*math.Pow(a, 1/2.4)-0.055, c)
}

type mat3 [3][3]float64

func (m mat3) mul(v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func (m mat3) inverse() mat3 {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, i := m[2][0], m[2][1], m[2][2]
	A := e*i - f*h
	B := -(d*i - f*g)
	C := d*h - e*g
	det := a*A + b*B + c*C
	return mat3{
		{A / det, -(b*i - c*h) / det, (b*f - c*e) / det},
		{B / det, (a*i - c*g) / det, -(a*f - c*d) / det},
		{C / det, -(a*h - b*g) / det, (a*e - b*d) / det},
	}
}

var (
	srgbToXYZ = mat3{
		{0.41239079926595934, 0.357584339383878, 0.1804807884018343},
		{0.21263900587151027, 0.715168678767756, 0.07219231536073371},
		{0.01933081871559182, 0.11919477979462598, 0.9505321522496607},
	}
	xyzToSRGB = mat3{
		{3.2409699419045226, -1.537383177570094, -0.4986107602930034},
		{-0.9692436362808796, 1.8759675015077202, 0.04155505740717559},
		{0.05563007969699366, -0.20397695888897652, 1.0569715142428786},
	}
	d65ToD50 = mat3{
		{1.0479297925449969, 0.022946870601609652, -0.05019226628920524},
		{0.02962780877005599, 0.9904344267538799, -0.017073799063418826},
		{-0.009243040646204504, 0.015055191490298152, 0.7518742814281371},
	}
	d50ToD65 = mat3{
		{0.955473421488075, -0.02309845494876471, 0.06325924320057072},
		{-0.0283697093338637, 1.0099953980813041, 0.021041441191917323},
		{0.012314014864481998, -0.020507649298898964, 1.330365926242124},
	}
	d50White = [3]float64{0.3457 / 0.3585, 1, (1 - 0.3457 - 0.3585) / 0.3585}
)

type rgbSpace struct {
	toXYZ   mat3 // linear -> XYZ (D65 unless d50)
	fromXYZ mat3
	d50     bool
	toLin   func(float64) float64
	fromLin func(float64) float64
}

var rgbSpaces = map[string]*rgbSpace{}

func init() {
	ident := func(x float64) float64 { return x }
	gammaA98 := func(x float64) float64 { return math.Copysign(math.Pow(math.Abs(x), 563.0/256), x) }
	invA98 := func(x float64) float64 { return math.Copysign(math.Pow(math.Abs(x), 256.0/563), x) }
	proLin := func(x float64) float64 {
		a := math.Abs(x)
		if a <= 16.0/512 {
			return x / 16
		}
		return math.Copysign(math.Pow(a, 1.8), x)
	}
	proGam := func(x float64) float64 {
		a := math.Abs(x)
		if a >= 1.0/512 {
			return math.Copysign(math.Pow(a, 1/1.8), x)
		}
		return 16 * x
	}
	const al, be = 1.09929682680944, 0.018053968510807
	r2020Lin := func(x float64) float64 {
		a := math.Abs(x)
		if a < be*4.5 {
			return x / 4.5
		}
		return math.Copysign(math.Pow((a+al-1)/al, 1/0.45), x)
	}
	r2020Gam := func(x float64) float64 {
		a := math.Abs(x)
		if a > be {
			return math.Copysign(al*math.Pow(a, 0.45)-(al-1), x)
		}
		return 4.5 * x
	}
	add := func(name string, m mat3, d50 bool, toLin, fromLin func(float64) float64) {
		rgbSpaces[name] = &rgbSpace{toXYZ: m, fromXYZ: m.inverse(), d50: d50, toLin: toLin, fromLin: fromLin}
	}
	add("srgb", srgbToXYZ, false, srgbToLinear, linearToSRGB)
	rgbSpaces["srgb"].fromXYZ = xyzToSRGB
	add("srgb-linear", srgbToXYZ, false, ident, ident)
	rgbSpaces["srgb-linear"].fromXYZ = xyzToSRGB
	add("display-p3", mat3{
		{0.4865709486482162, 0.26566769316909306, 0.1982172852343625},
		{0.2289745640697488, 0.6917385218365064, 0.079286914093745},
		{0, 0.04511338185890264, 1.043944368900976},
	}, false, srgbToLinear, linearToSRGB)
	add("a98-rgb", mat3{
		{0.5766690429101305, 0.1855582379065463, 0.1882286462349947},
		{0.29734497525053605, 0.6273635662554661, 0.07529145849399788},
		{0.02703136138641234, 0.07068885253582723, 0.9913375368376388},
	}, false, gammaA98, invA98)
	add("prophoto-rgb", mat3{
		{0.7977604896723027, 0.13518583717574031, 0.0313493495815248},
		{0.2880711282292934, 0.7118432178101014, 0.00008565396060525902},
		{0, 0, 0.8251046025104601},
	}, true, proLin, proGam)
	add("rec2020", mat3{
		{0.6369580483012914, 0.14461690358620832, 0.1688809751641721},
		{0.2627002120112671, 0.6779980715188708, 0.05930171646986196},
		{0, 0.028072693049087428, 1.060985057710791},
	}, false, r2020Lin, r2020Gam)
}

func spaceToXYZ65(space string, c [3]float64) (float64, float64, float64) {
	switch space {
	case "xyz", "xyz-d65":
		return c[0], c[1], c[2]
	case "xyz-d50":
		v := d50ToD65.mul(c)
		return v[0], v[1], v[2]
	}
	sp := rgbSpaces[space]
	if sp == nil {
		return 0, 0, 0
	}
	lin := [3]float64{sp.toLin(c[0]), sp.toLin(c[1]), sp.toLin(c[2])}
	v := sp.toXYZ.mul(lin)
	if sp.d50 {
		v = d50ToD65.mul(v)
	}
	return v[0], v[1], v[2]
}

func xyz65ToSpace(space string, x, y, z float64) [3]float64 {
	v := [3]float64{x, y, z}
	switch space {
	case "xyz", "xyz-d65":
		return v
	case "xyz-d50":
		return d65ToD50.mul(v)
	}
	sp := rgbSpaces[space]
	if sp == nil {
		return v
	}
	if sp.d50 {
		v = d65ToD50.mul(v)
	}
	l := sp.fromXYZ.mul(v)
	return [3]float64{sp.fromLin(l[0]), sp.fromLin(l[1]), sp.fromLin(l[2])}
}

func xyz65ToSRGB(x, y, z float64) (float64, float64, float64) {
	l := xyzToSRGB.mul([3]float64{x, y, z})
	return linearToSRGB(l[0]), linearToSRGB(l[1]), linearToSRGB(l[2])
}

func srgbToXYZ65(r, g, b float64) (float64, float64, float64) {
	v := srgbToXYZ.mul([3]float64{srgbToLinear(r), srgbToLinear(g), srgbToLinear(b)})
	return v[0], v[1], v[2]
}

const (
	labKappa   = 24389.0 / 27
	labEpsilon = 216.0 / 24389
)

func labToSRGB(L, a, b float64) (float64, float64, float64) {
	f1 := (L + 16) / 116
	f0 := a/500 + f1
	f2 := f1 - b/200
	var xyz [3]float64
	if c := f0 * f0 * f0; c > labEpsilon {
		xyz[0] = c
	} else {
		xyz[0] = (116*f0 - 16) / labKappa
	}
	if L > labKappa*labEpsilon {
		xyz[1] = f1 * f1 * f1
	} else {
		xyz[1] = L / labKappa
	}
	if c := f2 * f2 * f2; c > labEpsilon {
		xyz[2] = c
	} else {
		xyz[2] = (116*f2 - 16) / labKappa
	}
	for i := range xyz {
		xyz[i] *= d50White[i]
	}
	v := d50ToD65.mul(xyz)
	return xyz65ToSRGB(v[0], v[1], v[2])
}

func srgbToLab(r, g, b float64) (float64, float64, float64) {
	x, y, z := srgbToXYZ65(r, g, b)
	v := d65ToD50.mul([3]float64{x, y, z})
	var f [3]float64
	for i := range v {
		t := v[i] / d50White[i]
		if t > labEpsilon {
			f[i] = math.Cbrt(t)
		} else {
			f[i] = (labKappa*t + 16) / 116
		}
	}
	return 116*f[1] - 16, 500 * (f[0] - f[1]), 200 * (f[1] - f[2])
}

func oklabToSRGB(L, a, b float64) (float64, float64, float64) {
	l := L + 0.3963377774*a + 0.2158037573*b
	m := L - 0.1055613458*a - 0.0638541728*b
	s := L - 0.0894841775*a - 1.2914855480*b
	l, m, s = l*l*l, m*m*m, s*s*s
	r := 4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	bb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	return linearToSRGB(r), linearToSRGB(g), linearToSRGB(bb)
}

func srgbToOklab(r, g, b float64) (float64, float64, float64) {
	r, g, b = srgbToLinear(r), srgbToLinear(g), srgbToLinear(b)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s
}

// InterpolateColor interpolates two colors in premultiplied sRGB.
func InterpolateColor(a, b Color, t float64) Color {
	fa, fb := a.toF(), b.toF()
	r := interpolateInSpace("srgb", "", [3]float64{fa.r, fa.g, fa.b}, [3]float64{fb.r, fb.g, fb.b}, fa.a, fb.a, t)
	return rgbaF{r[0], r[1], r[2], r[3]}.toColor()
}
