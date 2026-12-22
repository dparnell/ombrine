package filter

import (
	"image"
	"math"
)

// ColorMatrix implements feColorMatrix with a full 4x5 row-major matrix.
// The matrix is applied to unpremultiplied components in [0,1] (the fifth
// column is an offset in the same [0,1] scale); results are clamped and
// re-premultiplied. Transparent pixels (including those outside src) are
// processed too, so an alpha offset can make them visible.
func ColorMatrix(src *image.RGBA, r image.Rectangle, m [20]float64) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	for i, v := range m {
		if v != v || math.IsInf(v, 0) {
			m[i] = 0
		}
	}
	apply := func(cr, cg, cb, ca float64) (uint8, uint8, uint8, uint8) {
		nr := m[0]*cr + m[1]*cg + m[2]*cb + m[3]*ca + m[4]
		ng := m[5]*cr + m[6]*cg + m[7]*cb + m[8]*ca + m[9]
		nb := m[10]*cr + m[11]*cg + m[12]*cb + m[13]*ca + m[14]
		na := m[15]*cr + m[16]*cg + m[17]*cb + m[18]*ca + m[19]
		return premul8(nr, ng, nb, na)
	}
	tr, tg, tb, ta := apply(0, 0, 0, 0)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			pr, pg, pb, pa := at(src, x, y, EdgeNone)
			var o0, o1, o2, o3 uint8
			if pa == 0 {
				o0, o1, o2, o3 = tr, tg, tb, ta
			} else {
				o0, o1, o2, o3 = apply(unpremul(pr, pg, pb, pa))
			}
			dst.Pix[di], dst.Pix[di+1], dst.Pix[di+2], dst.Pix[di+3] = o0, o1, o2, o3
			di += 4
		}
	}
	return dst
}

// IdentityMatrix is the identity color matrix.
var IdentityMatrix = [20]float64{
	1, 0, 0, 0, 0,
	0, 1, 0, 0, 0,
	0, 0, 1, 0, 0,
	0, 0, 0, 1, 0,
}

// SaturateMatrix returns the feColorMatrix type="saturate" matrix (also CSS
// saturate()).
func SaturateMatrix(s float64) [20]float64 {
	return [20]float64{
		0.213 + 0.787*s, 0.715 - 0.715*s, 0.072 - 0.072*s, 0, 0,
		0.213 - 0.213*s, 0.715 + 0.285*s, 0.072 - 0.072*s, 0, 0,
		0.213 - 0.213*s, 0.715 - 0.715*s, 0.072 + 0.928*s, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// HueRotateMatrix returns the feColorMatrix type="hueRotate" matrix (also
// CSS hue-rotate()); deg is in degrees.
func HueRotateMatrix(deg float64) [20]float64 {
	s, c := math.Sincos(deg * math.Pi / 180)
	return [20]float64{
		0.213 + c*0.787 - s*0.213, 0.715 - c*0.715 - s*0.715, 0.072 - c*0.072 + s*0.928, 0, 0,
		0.213 - c*0.213 + s*0.143, 0.715 + c*0.285 + s*0.140, 0.072 - c*0.072 - s*0.283, 0, 0,
		0.213 - c*0.213 - s*0.787, 0.715 - c*0.715 + s*0.715, 0.072 + c*0.928 + s*0.072, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// LuminanceToAlphaMatrix returns the feColorMatrix type="luminanceToAlpha"
// matrix.
func LuminanceToAlphaMatrix() [20]float64 {
	return [20]float64{
		0, 0, 0, 0, 0,
		0, 0, 0, 0, 0,
		0, 0, 0, 0, 0,
		0.2125, 0.7154, 0.0721, 0, 0,
	}
}

// Grayscale returns the CSS grayscale(a) matrix (a clamped to [0,1]).
func Grayscale(a float64) [20]float64 {
	g := 1 - clamp01(a)
	return [20]float64{
		0.2126 + 0.7874*g, 0.7152 - 0.7152*g, 0.0722 - 0.0722*g, 0, 0,
		0.2126 - 0.2126*g, 0.7152 + 0.2848*g, 0.0722 - 0.0722*g, 0, 0,
		0.2126 - 0.2126*g, 0.7152 - 0.7152*g, 0.0722 + 0.9278*g, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// Sepia returns the CSS sepia(a) matrix (a clamped to [0,1]).
func Sepia(a float64) [20]float64 {
	g := 1 - clamp01(a)
	return [20]float64{
		0.393 + 0.607*g, 0.769 - 0.769*g, 0.189 - 0.189*g, 0, 0,
		0.349 - 0.349*g, 0.686 + 0.314*g, 0.168 - 0.168*g, 0, 0,
		0.272 - 0.272*g, 0.534 - 0.534*g, 0.131 + 0.869*g, 0, 0,
		0, 0, 0, 1, 0,
	}
}

// Saturate returns the CSS saturate(a) matrix (alias of SaturateMatrix).
func Saturate(a float64) [20]float64 { return SaturateMatrix(math.Max(a, 0)) }

// HueRotate returns the CSS hue-rotate(deg) matrix.
func HueRotate(deg float64) [20]float64 { return HueRotateMatrix(deg) }

func linearMatrix(slope, intercept float64, alpha bool) [20]float64 {
	m := IdentityMatrix
	m[0], m[6], m[12] = slope, slope, slope
	m[4], m[9], m[14] = intercept, intercept, intercept
	if alpha {
		m[18] = slope
		m[19] = intercept
	}
	return m
}

// Brightness returns the CSS brightness(a) matrix.
func Brightness(a float64) [20]float64 { return linearMatrix(math.Max(a, 0), 0, false) }

// Contrast returns the CSS contrast(a) matrix.
func Contrast(a float64) [20]float64 {
	a = math.Max(a, 0)
	return linearMatrix(a, -0.5*a+0.5, false)
}

// Invert returns the CSS invert(a) matrix (a clamped to [0,1]).
func Invert(a float64) [20]float64 {
	a = clamp01(a)
	return linearMatrix(1-2*a, a, false)
}

// Opacity returns the CSS opacity(a) matrix (a clamped to [0,1]).
func Opacity(a float64) [20]float64 {
	m := IdentityMatrix
	m[18] = clamp01(a)
	return m
}

// TransferType selects a feComponentTransfer function.
type TransferType int

const (
	TransferIdentity TransferType = iota
	TransferTable
	TransferDiscrete
	TransferLinear
	TransferGamma
)

// TransferFunc is one feFuncR/G/B/A. Fields have no implicit defaults:
// use DefaultTransfer to get the spec's attribute defaults (slope=1,
// amplitude=1, exponent=1).
type TransferFunc struct {
	Type        TransferType
	TableValues []float64
	Slope       float64
	Intercept   float64
	Amplitude   float64
	Exponent    float64
	Offset      float64
}

// DefaultTransfer returns a TransferFunc of type t with the SVG attribute
// defaults filled in.
func DefaultTransfer(t TransferType) TransferFunc {
	return TransferFunc{Type: t, Slope: 1, Amplitude: 1, Exponent: 1}
}

func (f *TransferFunc) eval(c float64) float64 {
	switch f.Type {
	case TransferTable:
		n := len(f.TableValues) - 1
		if n < 0 {
			return c
		}
		if n == 0 {
			return f.TableValues[0]
		}
		k := int(math.Floor(c * float64(n)))
		if k >= n {
			return f.TableValues[n]
		}
		if k < 0 {
			k = 0
		}
		v0, v1 := f.TableValues[k], f.TableValues[k+1]
		return v0 + (c-float64(k)/float64(n))*float64(n)*(v1-v0)
	case TransferDiscrete:
		n := len(f.TableValues)
		if n == 0 {
			return c
		}
		k := int(math.Floor(c * float64(n)))
		if k >= n {
			k = n - 1
		}
		if k < 0 {
			k = 0
		}
		return f.TableValues[k]
	case TransferLinear:
		return f.Slope*c + f.Intercept
	case TransferGamma:
		return f.Amplitude*math.Pow(c, f.Exponent) + f.Offset
	}
	return c
}

func (f *TransferFunc) lut() *[256]uint8 {
	var t [256]uint8
	for i := range t {
		v := f.eval(float64(i) / 255)
		t[i] = to8(v)
	}
	return &t
}

// ComponentTransfer implements feComponentTransfer. The functions apply to
// unpremultiplied 8-bit components via 256-entry lookup tables.
func ComponentTransfer(src *image.RGBA, r image.Rectangle, fr, fg, fb, fa TransferFunc) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	lr, lg, lb, la := fr.lut(), fg.lut(), fb.lut(), fa.lut()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			pr, pg, pb, pa := at(src, x, y, EdgeNone)
			ur, ug, ub := unpremulByte(pr, pa), unpremulByte(pg, pa), unpremulByte(pb, pa)
			a := la[pa]
			dst.Pix[di] = mul8(lr[ur], a)
			dst.Pix[di+1] = mul8(lg[ug], a)
			dst.Pix[di+2] = mul8(lb[ub], a)
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func unpremulByte(c, a uint8) uint8 {
	if a == 0 {
		return 0
	}
	if c >= a {
		return 255
	}
	return uint8((uint32(c)*255 + uint32(a)/2) / uint32(a))
}

func mul8(a, b uint8) uint8 {
	t := uint32(a)*uint32(b) + 128
	return uint8((t + t>>8) >> 8)
}

var srgbToLinear, linearToSRGB [256]uint8

func init() {
	for i := range srgbToLinear {
		c := float64(i) / 255
		var l float64
		if c <= 0.04045 {
			l = c / 12.92
		} else {
			l = math.Pow((c+0.055)/1.055, 2.4)
		}
		srgbToLinear[i] = uint8(l*255 + 0.5)
		var s float64
		if c <= 0.0031308 {
			s = c * 12.92
		} else {
			s = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		linearToSRGB[i] = uint8(s*255 + 0.5)
	}
}

func convertInPlace(img *image.RGBA, lut *[256]uint8) {
	if img == nil {
		return
	}
	w := img.Rect.Dx()
	for y := 0; y < img.Rect.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for i := 0; i < len(row); i += 4 {
			a := row[i+3]
			if a == 0 {
				continue
			}
			if a == 255 {
				row[i], row[i+1], row[i+2] = lut[row[i]], lut[row[i+1]], lut[row[i+2]]
				continue
			}
			row[i] = mul8(lut[unpremulByte(row[i], a)], a)
			row[i+1] = mul8(lut[unpremulByte(row[i+1], a)], a)
			row[i+2] = mul8(lut[unpremulByte(row[i+2], a)], a)
		}
	}
}

// ToLinearRGB converts a premultiplied sRGB image to premultiplied linearRGB
// in place (8-bit lookup; dark values lose precision as in other browsers).
func ToLinearRGB(img *image.RGBA) { convertInPlace(img, &srgbToLinear) }

// ToSRGB converts a premultiplied linearRGB image to premultiplied sRGB in
// place.
func ToSRGB(img *image.RGBA) { convertInPlace(img, &linearToSRGB) }
