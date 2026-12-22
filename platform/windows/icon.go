package windows

import (
	"image"
	"math"
)

// iconPixels resamples src to n×n (box filter when shrinking, nearest
// when enlarging) and returns straight-alpha BGRA pixels, top-down.
func iconPixels(src image.Image, n int) []byte {
	b := src.Bounds()
	out := make([]byte, n*n*4)
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return out
	}
	for y := 0; y < n; y++ {
		y0 := b.Min.Y + y*sh/n
		y1 := max(b.Min.Y+(y+1)*sh/n, y0+1)
		for x := 0; x < n; x++ {
			x0 := b.Min.X + x*sw/n
			x1 := max(b.Min.X+(x+1)*sw/n, x0+1)
			var r, g, bl, a, cnt uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA() // premultiplied, 16-bit
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					a += uint64(ca)
					cnt++
				}
			}
			r, g, bl, a = r/cnt, g/cnt, bl/cnt, a/cnt
			o := (y*n + x) * 4
			if a > 0 {
				out[o+0] = uint8(min(255, bl*255/a))
				out[o+1] = uint8(min(255, g*255/a))
				out[o+2] = uint8(min(255, r*255/a))
			}
			out[o+3] = uint8(a >> 8)
		}
	}
	return out
}

// defaultIconPixels draws the built-in icon (a blue globe, as on X11) at
// size n as straight-alpha BGRA.
func defaultIconPixels(n int) []byte {
	out := make([]byte, n*n*4)
	c := float64(n) / 2
	r := c - 0.5
	lw := math.Max(0.6, float64(n)/24)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var cov, line float64
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					px := float64(x) + (float64(sx)+0.5)/4 - c
					py := float64(y) + (float64(sy)+0.5)/4 - c
					d := math.Hypot(px, py)
					if d > r {
						continue
					}
					cov++
					ex, ey := px/(r*0.5), py/r
					if math.Abs(py) < lw/2 || math.Abs(math.Abs(py)-r*0.5) < lw/2 || math.Abs(px) < lw/2 ||
						math.Abs(math.Hypot(ex, ey)-1)*r*0.5 < lw/2 || d > r-lw {
						line++
					}
				}
			}
			if cov == 0 {
				continue
			}
			t := line / cov
			mix := func(a, b float64) uint8 { return uint8(a*(1-t) + b*t + 0.5) }
			o := (y*n + x) * 4
			out[o+0] = mix(0xd9, 0xff) // B
			out[o+1] = mix(0x6f, 0xf4) // G
			out[o+2] = mix(0x1e, 0xe8) // R
			out[o+3] = uint8(255*cov/16 + 0.5)
		}
	}
	return out
}
