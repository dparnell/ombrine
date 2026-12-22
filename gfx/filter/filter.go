// Package filter implements SVG 1.1 / Filter Effects Module Level 1 filter
// primitives and the CSS filter() shorthand functions on premultiplied
// *image.RGBA images (standard Go image.RGBA semantics: 8-bit premultiplied
// sRGB-or-linear values, depending on the caller's color-interpolation).
//
// Conventions (apply to every primitive in this package):
//
//   - Every primitive takes an explicit output rectangle r (the primitive
//     subregion, in the same pixel coordinate space as the inputs) and returns
//     a NEW *image.RGBA whose Bounds() == r. Inputs are never modified (except
//     for the explicitly in-place helpers BlurAlpha, ToLinearRGB, ToSRGB).
//   - Inputs may have any Bounds (Min need not be 0,0). Pixels outside an
//     input's Bounds are transparent black, unless an EdgeMode parameter says
//     otherwise; for EdgeDuplicate/EdgeWrap the input's Bounds are the edges.
//   - Inputs may be nil, which is treated as a fully transparent image.
//   - If r is empty or larger than MaxPixels pixels, an empty image (zero
//     size, Bounds().Empty()) is returned instead of allocating.
//   - Coordinates and lengths (offsets, blur deviations, radii, light
//     positions) are in pixel units: the caller converts from filter user
//     space (primitiveUnits, CTM scale) before calling.
//   - Color values are processed in whatever color space the data is in;
//     use ToLinearRGB/ToSRGB to implement color-interpolation-filters.
package filter

import (
	"image"
	"image/color"
	"math"
)

// MaxPixels bounds the size of any image (output or intermediate buffer)
// allocated by this package. Requests above it yield empty results.
var MaxPixels = 1 << 26

// EdgeMode determines how input pixels outside the input bounds are sampled.
type EdgeMode int

const (
	EdgeNone      EdgeMode = iota // transparent black
	EdgeDuplicate                 // clamp to the nearest edge pixel
	EdgeWrap                      // tile the input
)

// Channel selects an RGBA component (feDisplacementMap).
type Channel int

const (
	ChannelR Channel = iota
	ChannelG
	ChannelB
	ChannelA
)

// newRGBA allocates the result image for region r, or an empty image when r
// is empty or too large.
func newRGBA(r image.Rectangle) *image.RGBA {
	if r.Empty() || !sizeOK(r.Dx(), r.Dy()) {
		return &image.RGBA{Rect: image.Rectangle{Min: r.Min, Max: r.Min}}
	}
	return image.NewRGBA(r)
}

func sizeOK(w, h int) bool {
	if w <= 0 || h <= 0 {
		return w >= 0 && h >= 0
	}
	return int64(w)*int64(h) <= int64(MaxPixels)
}

// mapCoord maps a coordinate v into [lo, hi) according to edge mode; ok is
// false if the sample is transparent black.
func mapCoord(v, lo, hi int, edge EdgeMode) (int, bool) {
	if v >= lo && v < hi {
		return v, true
	}
	if hi <= lo {
		return 0, false
	}
	switch edge {
	case EdgeDuplicate:
		if v < lo {
			return lo, true
		}
		return hi - 1, true
	case EdgeWrap:
		n := hi - lo
		m := (v - lo) % n
		if m < 0 {
			m += n
		}
		return lo + m, true
	}
	return 0, false
}

// at returns the premultiplied pixel of img at (x,y) using edge mode.
func at(img *image.RGBA, x, y int, edge EdgeMode) (r, g, b, a uint8) {
	if img == nil {
		return
	}
	bd := img.Rect
	xx, ok := mapCoord(x, bd.Min.X, bd.Max.X, edge)
	if !ok {
		return
	}
	yy, ok := mapCoord(y, bd.Min.Y, bd.Max.Y, edge)
	if !ok {
		return
	}
	i := (yy-bd.Min.Y)*img.Stride + (xx-bd.Min.X)*4
	p := img.Pix[i : i+4 : i+4]
	return p[0], p[1], p[2], p[3]
}

// copyRegion copies src into dst over dst's bounds (transparent outside src).
func copyRegion(dst, src *image.RGBA) {
	if src == nil || dst.Rect.Empty() {
		return
	}
	in := dst.Rect.Intersect(src.Rect)
	if in.Empty() {
		return
	}
	n := in.Dx() * 4
	for y := in.Min.Y; y < in.Max.Y; y++ {
		di := dst.PixOffset(in.Min.X, y)
		si := src.PixOffset(in.Min.X, y)
		copy(dst.Pix[di:di+n], src.Pix[si:si+n])
	}
}

// Copy returns a copy of src restricted to r (transparent outside src).
func Copy(src *image.RGBA, r image.Rectangle) *image.RGBA {
	dst := newRGBA(r)
	copyRegion(dst, src)
	return dst
}

func clamp01(v float64) float64 {
	if v < 0 || v != v {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func to8(v float64) uint8 {
	v = clamp01(v)
	return uint8(v*255 + 0.5)
}

// unpremul returns straight-alpha components in [0,1].
func unpremul(r, g, b, a uint8) (float64, float64, float64, float64) {
	if a == 0 {
		return 0, 0, 0, 0
	}
	fa := float64(a)
	return math.Min(float64(r)/fa, 1), math.Min(float64(g)/fa, 1), math.Min(float64(b)/fa, 1), fa / 255
}

// premul8 converts straight components in [0,1] to premultiplied 8-bit.
func premul8(r, g, b, a float64) (uint8, uint8, uint8, uint8) {
	a = clamp01(a)
	a8 := uint8(a*255 + 0.5)
	af := float64(a8) / 255
	return to8(clamp01(r) * af), to8(clamp01(g) * af), to8(clamp01(b) * af), a8
}

// Flood fills r with color c (straight alpha) multiplied by opacity.
func Flood(r image.Rectangle, c color.NRGBA, opacity float64) *image.RGBA {
	dst := newRGBA(r)
	pr, pg, pb, pa := premul8(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255, float64(c.A)/255*clamp01(opacity))
	if pa == 0 {
		return dst
	}
	for i := 0; i+4 <= len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = pr, pg, pb, pa
	}
	return dst
}

// Offset shifts src by (dx, dy) pixels. Fractional offsets are rounded to the
// nearest whole pixel (half away from zero).
func Offset(src *image.RGBA, r image.Rectangle, dx, dy float64) *image.RGBA {
	dst := newRGBA(r)
	if src == nil || dst.Rect.Empty() {
		return dst
	}
	ox, oy := roundOff(dx), roundOff(dy)
	shifted := &image.RGBA{Pix: src.Pix, Stride: src.Stride, Rect: src.Rect.Add(image.Pt(ox, oy))}
	if !okShift(src.Rect, ox, oy) {
		return dst
	}
	copyRegion(dst, shifted)
	return dst
}

func roundOff(v float64) int {
	if v != v || math.IsInf(v, 0) {
		return 0
	}
	if v > 1<<28 {
		return 1 << 28
	}
	if v < -(1 << 28) {
		return -(1 << 28)
	}
	return int(math.Round(v))
}

func okShift(b image.Rectangle, ox, oy int) bool {
	const lim = 1 << 29
	return b.Min.X+ox > -lim && b.Max.X+ox < lim && b.Min.Y+oy > -lim && b.Max.Y+oy < lim
}

// Tile fills r by tiling the srcTile region of src (feTile). srcTile is
// normally the input primitive's subregion.
func Tile(src *image.RGBA, srcTile image.Rectangle, r image.Rectangle) *image.RGBA {
	dst := newRGBA(r)
	if src == nil || srcTile.Empty() || dst.Rect.Empty() {
		return dst
	}
	w, h := srcTile.Dx(), srcTile.Dy()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := srcTile.Min.Y + mod(y-srcTile.Min.Y, h)
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			sx := srcTile.Min.X + mod(x-srcTile.Min.X, w)
			cr, cg, cb, ca := at(src, sx, sy, EdgeNone)
			dst.Pix[di], dst.Pix[di+1], dst.Pix[di+2], dst.Pix[di+3] = cr, cg, cb, ca
			di += 4
		}
	}
	return dst
}

func mod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}
