package filter

import (
	"image"
	"math"
)

// TurbulenceParams configures feTurbulence.
type TurbulenceParams struct {
	BaseFreqX, BaseFreqY float64
	NumOctaves           int
	Seed                 float64 // truncated toward zero, per Filter Effects 1
	Stitch               bool
	FractalNoise         bool // false = turbulence
	// Transform maps pixel coordinates (x, y of the pixel's top-left corner)
	// to filter user space: (A*x + C*y + E, B*x + D*y + F) with the array
	// laid out {A, B, C, D, E, F}. The zero value means identity.
	Transform [6]float64
	// Tile is the stitching tile {x, y, w, h} in user space (normally the
	// primitive subregion). The zero value means r (in pixel units mapped
	// through an identity transform).
	Tile [4]float64
}

// MaxOctaves caps NumOctaves (higher octaves are below 8-bit precision).
const MaxOctaves = 24

const (
	tBSize   = 0x100
	tBM      = 0xff
	tPerlinN = 0x1000
	randM    = 2147483647
	randA    = 16807
	randQ    = 127773
	randR    = 2836
)

type turbulence struct {
	lattice  [tBSize + tBSize + 2]int
	gradient [4][tBSize + tBSize + 2][2]float64
}

type stitchInfo struct {
	width, height, wrapX, wrapY int
}

func setupSeed(seed int64) int64 {
	if seed <= 0 {
		seed = -(seed % (randM - 1)) + 1
	}
	if seed > randM-1 {
		seed = randM - 1
	}
	return seed
}

func random(seed int64) int64 {
	r := randA*(seed%randQ) - randR*(seed/randQ)
	if r <= 0 {
		r += randM
	}
	return r
}

func newTurbulence(seed int64) *turbulence {
	t := &turbulence{}
	seed = setupSeed(seed)
	var i int
	for k := 0; k < 4; k++ {
		for i = 0; i < tBSize; i++ {
			t.lattice[i] = i
			for j := 0; j < 2; j++ {
				seed = random(seed)
				t.gradient[k][i][j] = float64((seed%(tBSize+tBSize))-tBSize) / tBSize
			}
			g := &t.gradient[k][i]
			s := math.Sqrt(g[0]*g[0] + g[1]*g[1])
			if s != 0 {
				g[0] /= s
				g[1] /= s
			}
		}
	}
	for i--; i > 0; i-- {
		k := t.lattice[i]
		seed = random(seed)
		j := int(seed % tBSize)
		t.lattice[i] = t.lattice[j]
		t.lattice[j] = k
	}
	for i = 0; i < tBSize+2; i++ {
		t.lattice[tBSize+i] = t.lattice[i]
		for k := 0; k < 4; k++ {
			t.gradient[k][tBSize+i] = t.gradient[k][i]
		}
	}
	return t
}

func sCurve(t float64) float64     { return t * t * (3 - 2*t) }
func lerp(t, a, b float64) float64 { return a + t*(b-a) }
func truncInt(v float64) int       { return int(v) }

func (t *turbulence) noise2(ch int, vx, vy float64, st *stitchInfo) float64 {
	tt := vx + tPerlinN
	bx0 := truncInt(tt)
	rx0 := tt - float64(bx0)
	bx1 := bx0 + 1
	rx1 := rx0 - 1
	tt = vy + tPerlinN
	by0 := truncInt(tt)
	ry0 := tt - float64(by0)
	by1 := by0 + 1
	ry1 := ry0 - 1
	bx0 &= tBM
	bx1 &= tBM
	by0 &= tBM
	by1 &= tBM
	if st != nil {
		// stitching compares against wrap values on the unmasked lattice
		// coordinates; recompute them unmasked.
		ux0 := truncInt(vx + tPerlinN)
		uy0 := truncInt(vy + tPerlinN)
		ux1, uy1 := ux0+1, uy0+1
		if ux0 >= st.wrapX {
			ux0 -= st.width
		}
		if ux1 >= st.wrapX {
			ux1 -= st.width
		}
		if uy0 >= st.wrapY {
			uy0 -= st.height
		}
		if uy1 >= st.wrapY {
			uy1 -= st.height
		}
		bx0, bx1, by0, by1 = ux0&tBM, ux1&tBM, uy0&tBM, uy1&tBM
	}
	i := t.lattice[bx0]
	j := t.lattice[bx1]
	b00 := t.lattice[i+by0]
	b10 := t.lattice[j+by0]
	b01 := t.lattice[i+by1]
	b11 := t.lattice[j+by1]
	sx := sCurve(rx0)
	sy := sCurve(ry0)
	g := &t.gradient[ch]
	u := rx0*g[b00][0] + ry0*g[b00][1]
	v := rx1*g[b10][0] + ry0*g[b10][1]
	a := lerp(sx, u, v)
	u = rx0*g[b01][0] + ry1*g[b01][1]
	v = rx1*g[b11][0] + ry1*g[b11][1]
	b := lerp(sx, u, v)
	return lerp(sy, a, b)
}

func (t *turbulence) turb(ch int, px, py float64, p *TurbulenceParams, fx, fy float64, st0 *stitchInfo) float64 {
	var st stitchInfo
	var stp *stitchInfo
	if st0 != nil {
		st = *st0
		stp = &st
	}
	sum := 0.0
	vx, vy := px*fx, py*fy
	ratio := 1.0
	for o := 0; o < p.NumOctaves; o++ {
		n := t.noise2(ch, vx, vy, stp)
		if p.FractalNoise {
			sum += n / ratio
		} else {
			sum += math.Abs(n) / ratio
		}
		vx *= 2
		vy *= 2
		ratio *= 2
		if stp != nil {
			st.width *= 2
			st.wrapX = 2*st.wrapX - tPerlinN
			st.height *= 2
			st.wrapY = 2*st.wrapY - tPerlinN
		}
	}
	return sum
}

// Turbulence implements feTurbulence using the SVG 1.1 reference
// algorithm. The output is premultiplied (the algorithm produces
// unpremultiplied color).
func Turbulence(r image.Rectangle, p TurbulenceParams) *image.RGBA {
	dst := newRGBA(r)
	if dst.Rect.Empty() {
		return dst
	}
	if p.NumOctaves > MaxOctaves {
		p.NumOctaves = MaxOctaves
	}
	fx, fy := p.BaseFreqX, p.BaseFreqY
	if !(fx >= 0) || math.IsInf(fx, 0) || !(fy >= 0) || math.IsInf(fy, 0) || p.NumOctaves <= 0 {
		// negative frequency is an error: transparent black. Zero octaves
		// yields sum 0 for every channel.
		if p.NumOctaves <= 0 && fx >= 0 && fy >= 0 {
			p.NumOctaves = 0
		} else {
			return dst
		}
	}
	m := p.Transform
	if m == ([6]float64{}) {
		m = [6]float64{1, 0, 0, 1, 0, 0}
	}
	tile := p.Tile
	if tile == ([4]float64{}) {
		tile = [4]float64{float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy())}
	}
	var stp *stitchInfo
	if p.Stitch {
		tw, th := tile[2], tile[3]
		if fx != 0 && tw > 0 {
			lo := math.Floor(tw*fx) / tw
			hi := math.Ceil(tw*fx) / tw
			if lo > 0 && fx/lo < hi/fx {
				fx = lo
			} else {
				fx = hi
			}
		}
		if fy != 0 && th > 0 {
			lo := math.Floor(th*fy) / th
			hi := math.Ceil(th*fy) / th
			if lo > 0 && fy/lo < hi/fy {
				fy = lo
			} else {
				fy = hi
			}
		}
		st := stitchInfo{}
		st.width = int(tw*fx + 0.5)
		st.wrapX = int(tile[0]*fx + tPerlinN + float64(st.width))
		st.height = int(th*fy + 0.5)
		st.wrapY = int(tile[1]*fy + tPerlinN + float64(st.height))
		stp = &st
	}
	t := newTurbulence(int64(math.Trunc(clampF(p.Seed, -1e15, 1e15))))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		di := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			ux := m[0]*float64(x) + m[2]*float64(y) + m[4]
			uy := m[1]*float64(x) + m[3]*float64(y) + m[5]
			var c [4]float64
			for ch := 0; ch < 4; ch++ {
				v := t.turb(ch, ux, uy, &p, fx, fy, stp)
				if p.FractalNoise {
					v = (v + 1) / 2
				}
				c[ch] = v
			}
			o0, o1, o2, o3 := premul8(c[0], c[1], c[2], c[3])
			dst.Pix[di], dst.Pix[di+1], dst.Pix[di+2], dst.Pix[di+3] = o0, o1, o2, o3
			di += 4
		}
	}
	return dst
}

func clampF(v, lo, hi float64) float64 {
	if v != v {
		return 0
	}
	return math.Max(lo, math.Min(hi, v))
}
