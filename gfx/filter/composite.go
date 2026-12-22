package filter

import (
	"image"
	"math"
)

// CompositeOperator is a feComposite operator.
type CompositeOperator int

const (
	CompositeOver CompositeOperator = iota
	CompositeIn
	CompositeOut
	CompositeAtop
	CompositeXor
	CompositeArithmetic
	CompositeLighter // Filter Effects 2
)

// Composite implements feComposite: in is the source (A), in2 the
// destination (B). Arithmetic computes k1*A*B + k2*A + k3*B + k4 per
// premultiplied channel, clamped to [0,1] with color <= alpha.
func Composite(in, in2 *image.RGBA, r image.Rectangle, op CompositeOperator, k1, k2, k3, k4 float64) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	for _, k := range []*float64{&k1, &k2, &k3, &k4} {
		if *k != *k || math.IsInf(*k, 0) {
			*k = 0
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			ar, ag, ab, aa := at(in, x, y, EdgeNone)
			br, bg, bb, ba := at(in2, x, y, EdgeNone)
			out := dst.Pix[di : di+4 : di+4]
			switch op {
			case CompositeArithmetic:
				fa := [4]float64{float64(ar) / 255, float64(ag) / 255, float64(ab) / 255, float64(aa) / 255}
				fb := [4]float64{float64(br) / 255, float64(bg) / 255, float64(bb) / 255, float64(ba) / 255}
				var res [4]float64
				for c := 0; c < 4; c++ {
					res[c] = clamp01(k1*fa[c]*fb[c] + k2*fa[c] + k3*fb[c] + k4)
				}
				alpha := to8(res[3])
				out[3] = alpha
				for c := 0; c < 3; c++ {
					out[c] = min(to8(res[c]), alpha)
				}
			default:
				var fA, fB uint32 // factors scaled 0..255
				switch op {
				case CompositeOver:
					fA, fB = 255, 255-uint32(aa)
				case CompositeIn:
					fA, fB = uint32(ba), 0
				case CompositeOut:
					fA, fB = 255-uint32(ba), 0
				case CompositeAtop:
					fA, fB = uint32(ba), 255-uint32(aa)
				case CompositeXor:
					fA, fB = 255-uint32(ba), 255-uint32(aa)
				case CompositeLighter:
					fA, fB = 255, 255
				}
				out[0] = pd(ar, br, fA, fB)
				out[1] = pd(ag, bg, fA, fB)
				out[2] = pd(ab, bb, fA, fB)
				out[3] = pd(aa, ba, fA, fB)
			}
			di += 4
		}
	}
	return dst
}

func pd(a, b uint8, fA, fB uint32) uint8 {
	v := (uint32(a)*fA + uint32(b)*fB + 127) / 255
	if v > 255 {
		v = 255
	}
	return uint8(v)
}

// Merge implements feMerge: layers are composited with source-over in
// order, the first being the bottom-most. nil layers are skipped.
func Merge(r image.Rectangle, layers ...*image.RGBA) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	for _, l := range layers {
		if l == nil {
			continue
		}
		in := r.Intersect(l.Rect)
		for y := in.Min.Y; y < in.Max.Y; y++ {
			di := dst.PixOffset(in.Min.X, y)
			si := l.PixOffset(in.Min.X, y)
			for x := in.Min.X; x < in.Max.X; x++ {
				s := l.Pix[si : si+4 : si+4]
				d := dst.Pix[di : di+4 : di+4]
				if s[3] == 255 {
					copy(d, s)
				} else if s[3] != 0 {
					ia := 255 - uint32(s[3])
					d[0] = addSat(s[0], mul8(d[0], uint8(ia)))
					d[1] = addSat(s[1], mul8(d[1], uint8(ia)))
					d[2] = addSat(s[2], mul8(d[2], uint8(ia)))
					d[3] = addSat(s[3], mul8(d[3], uint8(ia)))
				}
				di += 4
				si += 4
			}
		}
	}
	return dst
}

// BlendMode is a W3C Compositing and Blending Level 1 blend mode.
type BlendMode int

const (
	BlendNormal BlendMode = iota
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendColorDodge
	BlendColorBurn
	BlendHardLight
	BlendSoftLight
	BlendDifference
	BlendExclusion
	BlendHue
	BlendSaturation
	BlendColor
	BlendLuminosity
)

// Blend implements feBlend: in is the source (top layer), in2 the backdrop.
// The result is cs*(1-ab) + cb*(1-as) + as*ab*B(Cb, Cs) with source-over
// alpha, per Compositing and Blending Level 1.
func Blend(in, in2 *image.RGBA, r image.Rectangle, mode BlendMode) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			sr, sg, sb, sa := at(in, x, y, EdgeNone)
			br, bg, bb, ba := at(in2, x, y, EdgeNone)
			o := BlendPixel(mode, [4]uint8{sr, sg, sb, sa}, [4]uint8{br, bg, bb, ba})
			copy(dst.Pix[di:di+4], o[:])
			di += 4
		}
	}
	return dst
}

// BlendPixel blends one premultiplied source pixel over a premultiplied
// backdrop pixel with the given mode.
func BlendPixel(mode BlendMode, s, b [4]uint8) [4]uint8 {
	if s[3] == 0 {
		return b
	}
	if b[3] == 0 || mode == BlendNormal {
		ia := uint8(255 - s[3])
		return [4]uint8{addSat(s[0], mul8(b[0], ia)), addSat(s[1], mul8(b[1], ia)), addSat(s[2], mul8(b[2], ia)), addSat(s[3], mul8(b[3], ia))}
	}
	as, ab := float64(s[3])/255, float64(b[3])/255
	cs := [3]float64{float64(s[0]) / 255 / as, float64(s[1]) / 255 / as, float64(s[2]) / 255 / as}
	cb := [3]float64{float64(b[0]) / 255 / ab, float64(b[1]) / 255 / ab, float64(b[2]) / 255 / ab}
	for i := range cs {
		cs[i] = math.Min(cs[i], 1)
		cb[i] = math.Min(cb[i], 1)
	}
	bl := BlendColors(mode, cb, cs)
	ao := as + ab*(1-as)
	var out [4]uint8
	a8 := to8(ao)
	for i := 0; i < 3; i++ {
		v := as*cs[i]*(1-ab) + ab*cb[i]*(1-as) + as*ab*bl[i]
		out[i] = min(to8(v), a8)
	}
	out[3] = a8
	return out
}

// BlendColors computes the blend function B(Cb, Cs) on unpremultiplied
// colors in [0,1].
func BlendColors(mode BlendMode, cb, cs [3]float64) [3]float64 {
	switch mode {
	case BlendHue:
		return setLum(setSat(cs, sat(cb)), lum(cb))
	case BlendSaturation:
		return setLum(setSat(cb, sat(cs)), lum(cb))
	case BlendColor:
		return setLum(cs, lum(cb))
	case BlendLuminosity:
		return setLum(cb, lum(cs))
	}
	var r [3]float64
	for i := 0; i < 3; i++ {
		r[i] = blendSep(mode, cb[i], cs[i])
	}
	return r
}

func blendSep(mode BlendMode, b, s float64) float64 {
	switch mode {
	case BlendMultiply:
		return b * s
	case BlendScreen:
		return b + s - b*s
	case BlendOverlay:
		return blendSep(BlendHardLight, s, b)
	case BlendDarken:
		return math.Min(b, s)
	case BlendLighten:
		return math.Max(b, s)
	case BlendColorDodge:
		if b == 0 {
			return 0
		}
		if s >= 1 {
			return 1
		}
		return math.Min(1, b/(1-s))
	case BlendColorBurn:
		if b >= 1 {
			return 1
		}
		if s <= 0 {
			return 0
		}
		return 1 - math.Min(1, (1-b)/s)
	case BlendHardLight:
		if s <= 0.5 {
			return b * 2 * s
		}
		return blendSep(BlendScreen, b, 2*s-1)
	case BlendSoftLight:
		if s <= 0.5 {
			return b - (1-2*s)*b*(1-b)
		}
		var d float64
		if b <= 0.25 {
			d = ((16*b-12)*b + 4) * b
		} else {
			d = math.Sqrt(b)
		}
		return b + (2*s-1)*(d-b)
	case BlendDifference:
		return math.Abs(b - s)
	case BlendExclusion:
		return b + s - 2*b*s
	}
	return s
}

func lum(c [3]float64) float64 { return 0.3*c[0] + 0.59*c[1] + 0.11*c[2] }

func clipColor(c [3]float64) [3]float64 {
	l := lum(c)
	n := math.Min(c[0], math.Min(c[1], c[2]))
	x := math.Max(c[0], math.Max(c[1], c[2]))
	if n < 0 {
		for i := range c {
			c[i] = l + (c[i]-l)*l/(l-n)
		}
	}
	if x > 1 {
		for i := range c {
			c[i] = l + (c[i]-l)*(1-l)/(x-l)
		}
	}
	return c
}

func setLum(c [3]float64, l float64) [3]float64 {
	d := l - lum(c)
	return clipColor([3]float64{c[0] + d, c[1] + d, c[2] + d})
}

func sat(c [3]float64) float64 {
	return math.Max(c[0], math.Max(c[1], c[2])) - math.Min(c[0], math.Min(c[1], c[2]))
}

func setSat(c [3]float64, s float64) [3]float64 {
	// indices of max, mid, min
	imax, imid, imin := 0, 1, 2
	if c[imax] < c[imid] {
		imax, imid = imid, imax
	}
	if c[imid] < c[imin] {
		imid, imin = imin, imid
	}
	if c[imax] < c[imid] {
		imax, imid = imid, imax
	}
	var r [3]float64
	if c[imax] > c[imin] {
		r[imid] = (c[imid] - c[imin]) * s / (c[imax] - c[imin])
		r[imax] = s
	}
	r[imin] = 0
	return r
}

func addSat(a, b uint8) uint8 {
	v := uint16(a) + uint16(b)
	if v > 255 {
		return 255
	}
	return uint8(v)
}
