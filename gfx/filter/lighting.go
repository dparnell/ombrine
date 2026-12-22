package filter

import (
	"image"
	"image/color"
	"math"
)

// LightType selects a light source for the lighting primitives.
type LightType int

const (
	DistantLight LightType = iota
	PointLight
	SpotLight
)

// Light describes feDistantLight / fePointLight / feSpotLight. Positions are
// in the same pixel coordinate space as the images (Z in pixels too).
type Light struct {
	Type               LightType
	Azimuth, Elevation float64 // degrees (DistantLight)
	X, Y, Z            float64 // position (PointLight, SpotLight)
	PointsAtX          float64 // SpotLight target
	PointsAtY          float64
	PointsAtZ          float64
	SpecularExponent   float64 // SpotLight focus; 0 is treated as the default 1
	LimitingConeAngle  float64 // degrees; used only if HasCone
	HasCone            bool
}

// DiffuseLighting implements feDiffuseLighting. The surface height is
// surfaceScale*alpha(src); the result is opaque:
// kd * N.L * lightColor.
func DiffuseLighting(src *image.RGBA, r image.Rectangle, surfaceScale, kd float64, c color.NRGBA, l Light) *image.RGBA {
	return lighting(src, r, surfaceScale, kd, 0, c, l, false)
}

// SpecularLighting implements feSpecularLighting: ks * pow(N.H, exp) *
// lightColor with alpha = max(R, G, B) (the result is used as
// premultiplied). specularExponent is clamped to [1, 128].
func SpecularLighting(src *image.RGBA, r image.Rectangle, surfaceScale, ks, specularExponent float64, c color.NRGBA, l Light) *image.RGBA {
	return lighting(src, r, surfaceScale, ks, specularExponent, c, l, true)
}

func finite(v float64) float64 {
	if v != v || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func lighting(src *image.RGBA, r image.Rectangle, ss, k, specExp float64, c color.NRGBA, l Light, specular bool) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	ss, k = finite(ss), finite(k)
	if k < 0 {
		k = 0
	}
	if specular {
		if !(specExp >= 1) {
			specExp = 1
		}
		if specExp > 128 {
			specExp = 128
		}
	}
	lc := [3]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
	var b image.Rectangle
	if src != nil {
		b = src.Rect
	}
	alpha := func(x, y int) float64 {
		if !image.Pt(x, y).In(b) {
			return 0
		}
		return float64(src.Pix[(y-b.Min.Y)*src.Stride+(x-b.Min.X)*4+3]) / 255
	}
	// distant light vector
	var dl [3]float64
	if l.Type == DistantLight {
		az, el := finite(l.Azimuth)*math.Pi/180, finite(l.Elevation)*math.Pi/180
		dl = [3]float64{math.Cos(az) * math.Cos(el), math.Sin(az) * math.Cos(el), math.Sin(el)}
	}
	// spot light setup
	var S [3]float64
	spotExp := finite(l.SpecularExponent)
	if spotExp == 0 {
		spotExp = 1
	}
	cosCone := -2.0
	if l.Type == SpotLight {
		S = norm3([3]float64{l.PointsAtX - l.X, l.PointsAtY - l.Y, l.PointsAtZ - l.Z})
		if l.HasCone {
			cosCone = math.Cos(math.Abs(finite(l.LimitingConeAngle)) * math.Pi / 180)
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			// surface normal (Sobel with edge kernels at the input bounds)
			inside := image.Pt(x, y).In(b)
			xl, xr, yt, yb := x-1, x+1, y-1, y+1
			if inside {
				if xl < b.Min.X {
					xl = x
				}
				if xr >= b.Max.X {
					xr = x
				}
				if yt < b.Min.Y {
					yt = y
				}
				if yb >= b.Max.Y {
					yb = y
				}
			}
			var nx, ny float64
			if xr != xl {
				var sum, wsum float64
				for _, rw := range [3][2]int{{yt, 1}, {y, 2}, {yb, 1}} {
					if rw[0] == y && rw[1] == 1 {
						continue // edge row collapsed onto centre row
					}
					w := float64(rw[1])
					sum += w * (alpha(xr, rw[0]) - alpha(xl, rw[0]))
					wsum += w
				}
				nx = -ss * sum / wsum * 2 / float64(xr-xl)
			}
			if yb != yt {
				var sum, wsum float64
				for _, cl := range [3][2]int{{xl, 1}, {x, 2}, {xr, 1}} {
					if cl[0] == x && cl[1] == 1 {
						continue
					}
					w := float64(cl[1])
					sum += w * (alpha(cl[0], yb) - alpha(cl[0], yt))
					wsum += w
				}
				ny = -ss * sum / wsum * 2 / float64(yb-yt)
			}
			N := norm3([3]float64{nx, ny, 1})
			var L [3]float64
			col := lc
			switch l.Type {
			case DistantLight:
				L = dl
			default:
				z := ss * alpha(x, y)
				L = norm3([3]float64{l.X - float64(x), l.Y - float64(y), l.Z - z})
				if l.Type == SpotLight {
					minusLS := -(L[0]*S[0] + L[1]*S[1] + L[2]*S[2])
					if minusLS <= 0 || minusLS < cosCone {
						col = [3]float64{}
					} else {
						f := math.Pow(minusLS, spotExp)
						col = [3]float64{lc[0] * f, lc[1] * f, lc[2] * f}
					}
				}
			}
			var f float64
			if specular {
				H := norm3([3]float64{L[0], L[1], L[2] + 1})
				nh := N[0]*H[0] + N[1]*H[1] + N[2]*H[2]
				if nh > 0 {
					f = k * math.Pow(nh, specExp)
				}
			} else {
				nl := N[0]*L[0] + N[1]*L[1] + N[2]*L[2]
				if nl > 0 {
					f = k * nl
				}
			}
			cr, cg, cb := to8(f*col[0]), to8(f*col[1]), to8(f*col[2])
			if specular {
				a := max(cr, cg, cb)
				dst.Pix[di], dst.Pix[di+1], dst.Pix[di+2], dst.Pix[di+3] = cr, cg, cb, a
			} else {
				dst.Pix[di], dst.Pix[di+1], dst.Pix[di+2], dst.Pix[di+3] = cr, cg, cb, 255
			}
			di += 4
		}
	}
	return dst
}

func norm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 || l != l {
		return [3]float64{0, 0, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
