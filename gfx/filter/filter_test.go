package filter

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func solid(r image.Rectangle, c [4]uint8) *image.RGBA {
	img := image.NewRGBA(r)
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:i+4], c[:])
	}
	return img
}

func px(img *image.RGBA, x, y int) [4]uint8 {
	i := img.PixOffset(x, y)
	return [4]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}
}

func near(a, b [4]uint8, tol int) bool {
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d < -tol || d > tol {
			return false
		}
	}
	return true
}

func alphaMass(img *image.RGBA) float64 {
	var s float64
	for i := 3; i < len(img.Pix); i += 4 {
		s += float64(img.Pix[i])
	}
	return s
}

func TestBlurMassAndVariance(t *testing.T) {
	for _, sigma := range []float64{0.8, 1.5, 3, 6, 10} {
		r := image.Rect(-100, -100, 101, 101)
		src := image.NewRGBA(r)
		// 9x9 opaque blob so 8-bit quantisation doesn't kill the tails
		for y := -4; y <= 4; y++ {
			for x := -4; x <= 4; x++ {
				i := src.PixOffset(x, y)
				copy(src.Pix[i:i+4], []uint8{255, 255, 255, 255})
			}
		}
		out := GaussianBlur(src, r, sigma, sigma, EdgeNone)
		if out.Bounds() != r {
			t.Fatalf("bounds %v", out.Bounds())
		}
		m0, m1 := alphaMass(src), alphaMass(out)
		if math.Abs(m1-m0)/m0 > 0.06 {
			t.Errorf("sigma %v: mass %v -> %v", sigma, m0, m1)
		}
		// variance along x
		var sx, sw float64
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				a := float64(px(out, x, y)[3])
				sx += a * float64(x*x)
				sw += a
			}
		}
		// The spec's three-box approximation has slightly lower variance
		// than sigma^2; compare against the plan's exact variance and loosely
		// against sigma^2.
		pv := sigma * sigma
		if plan := makePlan(sigma); plan.boxes != nil {
			pv = 0
			for _, b := range plan.boxes {
				d := float64(b[1] - b[0] + 1)
				pv += (d*d - 1) / 12
			}
		}
		if math.Abs(pv-sigma*sigma)/(sigma*sigma) > 0.2 {
			t.Errorf("sigma %v: plan variance %.2f too far from sigma^2", sigma, pv)
		}
		want := pv + 80.0/12.0 // plus blob variance (9 px box: (81-1)/12)
		got := sx / sw
		if math.Abs(got-want)/want > 0.06 {
			t.Errorf("sigma %v: variance %.3f want %.3f", sigma, got, want)
		}
		// symmetry
		for d := 1; d < 20; d++ {
			if px(out, d, 0) != px(out, -d, 0) || px(out, 0, d) != px(out, 0, -d) {
				// even box sizes are symmetric overall but allow 1 level
				if !near(px(out, d, 0), px(out, -d, 0), 1) || !near(px(out, 0, d), px(out, 0, -d), 1) {
					t.Errorf("sigma %v: asymmetric at %d: %v %v", sigma, d, px(out, d, 0), px(out, -d, 0))
					break
				}
			}
		}
	}
}

func TestBlurOneAxisAndZero(t *testing.T) {
	r := image.Rect(0, 0, 41, 41)
	src := image.NewRGBA(r)
	i := src.PixOffset(20, 20)
	copy(src.Pix[i:i+4], []uint8{0, 0, 255, 255})
	out := GaussianBlur(src, r, 4, 0, EdgeNone)
	if px(out, 20, 19)[3] != 0 || px(out, 25, 20)[3] == 0 {
		t.Errorf("x-only blur spread wrong: %v %v", px(out, 20, 19), px(out, 25, 20))
	}
	cp := GaussianBlur(src, r, 0, 0, EdgeNone)
	if px(cp, 20, 20) != [4]uint8{0, 0, 255, 255} {
		t.Errorf("zero blur should pass input through")
	}
}

func TestBlurEdgeModes(t *testing.T) {
	r := image.Rect(0, 0, 20, 20)
	src := solid(r, [4]uint8{100, 50, 0, 255})
	none := GaussianBlur(src, r, 3, 3, EdgeNone)
	dup := GaussianBlur(src, r, 3, 3, EdgeDuplicate)
	wrap := GaussianBlur(src, r, 3, 3, EdgeWrap)
	if px(none, 0, 0)[3] > 200 {
		t.Errorf("edge none corner should fade: %v", px(none, 0, 0))
	}
	if !near(px(dup, 0, 0), [4]uint8{100, 50, 0, 255}, 1) || !near(px(wrap, 0, 0), [4]uint8{100, 50, 0, 255}, 1) {
		t.Errorf("duplicate/wrap of uniform image should stay uniform: %v %v", px(dup, 0, 0), px(wrap, 0, 0))
	}
	if !near(px(none, 10, 10), [4]uint8{100, 50, 0, 255}, 1) {
		t.Errorf("centre changed %v", px(none, 10, 10))
	}
}

func TestBlurAlpha(t *testing.T) {
	a := image.NewAlpha(image.Rect(0, 0, 61, 61))
	a.Pix[30*a.Stride+30] = 255
	a.Pix[30*a.Stride+31] = 255
	BlurAlpha(a, 5)
	var s float64
	for _, v := range a.Pix {
		s += float64(v)
	}
	if math.Abs(s-510)/510 > 0.15 {
		t.Errorf("mass %v", s)
	}
	if a.Pix[30*a.Stride+30] == 255 {
		t.Errorf("not blurred")
	}
}

func TestColorMatrix(t *testing.T) {
	r := image.Rect(0, 0, 2, 1)
	src := image.NewRGBA(r)
	copy(src.Pix, []uint8{200, 100, 50, 255, 50, 25, 0, 128})
	id := ColorMatrix(src, r, IdentityMatrix)
	if !near(px(id, 0, 0), px(src, 0, 0), 0) || !near(px(id, 1, 0), px(src, 1, 0), 1) {
		t.Errorf("identity: %v %v", px(id, 0, 0), px(id, 1, 0))
	}
	g := ColorMatrix(src, r, SaturateMatrix(0))
	p := px(g, 0, 0)
	if p[0] != p[1] || p[1] != p[2] {
		t.Errorf("saturate(0) not gray: %v", p)
	}
	want := 0.213*200 + 0.715*100 + 0.072*50
	if math.Abs(float64(p[0])-want) > 1.5 {
		t.Errorf("saturate(0) gray value %v want %v", p[0], want)
	}
	l := ColorMatrix(src, r, LuminanceToAlphaMatrix())
	p = px(l, 0, 0)
	wantA := 0.2125*200 + 0.7154*100 + 0.0721*50
	if p[0] != 0 || math.Abs(float64(p[3])-wantA) > 1.5 {
		t.Errorf("luminanceToAlpha %v want alpha %v", p, wantA)
	}
	// alpha offset turns transparent into opaque
	m := IdentityMatrix
	m[4], m[19] = 1, 1
	o := ColorMatrix(nil, r, m)
	if px(o, 1, 0) != [4]uint8{255, 0, 0, 255} {
		t.Errorf("offset on transparent: %v", px(o, 1, 0))
	}
	// hue-rotate(0) == identity, invert(1)
	h := ColorMatrix(src, r, HueRotateMatrix(0))
	if !near(px(h, 0, 0), px(src, 0, 0), 1) {
		t.Errorf("hue 0: %v", px(h, 0, 0))
	}
	inv := ColorMatrix(src, r, Invert(1))
	if !near(px(inv, 0, 0), [4]uint8{55, 155, 205, 255}, 1) {
		t.Errorf("invert %v", px(inv, 0, 0))
	}
	op := ColorMatrix(src, r, Opacity(0.5))
	if !near(px(op, 0, 0), [4]uint8{100, 50, 25, 128}, 1) {
		t.Errorf("opacity %v", px(op, 0, 0))
	}
	gs := ColorMatrix(src, r, Grayscale(1))
	if q := px(gs, 0, 0); q[0] != q[1] || q[1] != q[2] {
		t.Errorf("grayscale %v", q)
	}
}

func TestComponentTransfer(t *testing.T) {
	r := image.Rect(0, 0, 1, 1)
	src := solid(r, [4]uint8{0, 64, 191, 255})
	tab := TransferFunc{Type: TransferTable, TableValues: []float64{1, 0}}
	disc := TransferFunc{Type: TransferDiscrete, TableValues: []float64{0, 0.5, 1}}
	gam := TransferFunc{Type: TransferGamma, Amplitude: 1, Exponent: 2, Offset: 0}
	id := DefaultTransfer(TransferIdentity)
	o := ComponentTransfer(src, r, tab, disc, gam, id)
	p := px(o, 0, 0)
	// R: table [1,0] on 0 -> 255. G: discrete 64/255=0.25 -> k=0 -> 0. B: (191/255)^2
	wantB := math.Pow(191.0/255, 2) * 255
	if p[0] != 255 || p[1] != 0 || math.Abs(float64(p[2])-wantB) > 1 || p[3] != 255 {
		t.Errorf("component transfer %v (wantB %.1f)", p, wantB)
	}
	src2 := solid(r, [4]uint8{0, 128, 0, 255})
	o2 := ComponentTransfer(src2, r, id, disc, id, id)
	if px(o2, 0, 0)[1] != 128 { // 0.502*3 = 1.5 -> k=1 -> 0.5
		t.Errorf("discrete mid %v", px(o2, 0, 0))
	}
	lin := DefaultTransfer(TransferLinear)
	lin.Slope, lin.Intercept = 0.5, 0.25
	o3 := ComponentTransfer(src2, r, lin, id, id, id)
	if px(o3, 0, 0)[0] != 64 {
		t.Errorf("linear %v", px(o3, 0, 0))
	}
}

func TestCompositeTruthTables(t *testing.T) {
	r := image.Rect(0, 0, 1, 1)
	A := solid(r, [4]uint8{255, 0, 0, 255})  // opaque red
	Bh := solid(r, [4]uint8{0, 0, 128, 128}) // half blue
	Ah := solid(r, [4]uint8{128, 0, 0, 128}) // half red
	cases := []struct {
		name string
		a, b *image.RGBA
		op   CompositeOperator
		want [4]uint8
	}{
		{"over", Ah, Bh, CompositeOver, [4]uint8{128, 0, 64, 192}},
		{"in", A, Bh, CompositeIn, [4]uint8{128, 0, 0, 128}},
		{"out", A, Bh, CompositeOut, [4]uint8{127, 0, 0, 127}},
		{"atop", Ah, Bh, CompositeAtop, [4]uint8{64, 0, 64, 128}},
		{"xor", Ah, Bh, CompositeXor, [4]uint8{64, 0, 64, 128}},
		{"lighter", Ah, Bh, CompositeLighter, [4]uint8{128, 0, 128, 255}},
		{"in-transparent", A, nil, CompositeIn, [4]uint8{}},
	}
	for _, c := range cases {
		got := px(Composite(c.a, c.b, r, c.op, 0, 0, 0, 0), 0, 0)
		if !near(got, c.want, 1) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	// arithmetic: k2=1,k3=1 == lighter-ish (sum, clamped)
	got := px(Composite(Ah, Bh, r, CompositeArithmetic, 0, 1, 1, 0), 0, 0)
	if !near(got, [4]uint8{128, 0, 128, 255}, 1) {
		t.Errorf("arithmetic sum %v", got)
	}
	// k1 only: A*B
	got = px(Composite(A, Bh, r, CompositeArithmetic, 1, 0, 0, 0), 0, 0)
	if !near(got, [4]uint8{0, 0, 0, 128}, 1) {
		t.Errorf("arithmetic product %v", got)
	}
	// k4 fills even transparent areas, colour clamped to alpha
	got = px(Composite(nil, nil, r, CompositeArithmetic, 0, 0, 0, 0.5), 0, 0)
	if !near(got, [4]uint8{128, 128, 128, 128}, 1) {
		t.Errorf("arithmetic k4 %v", got)
	}
}

func TestMerge(t *testing.T) {
	r := image.Rect(0, 0, 2, 1)
	bottom := solid(image.Rect(0, 0, 2, 1), [4]uint8{0, 0, 255, 255})
	top := solid(image.Rect(1, 0, 2, 1), [4]uint8{128, 0, 0, 128})
	o := Merge(r, bottom, nil, top)
	if px(o, 0, 0) != [4]uint8{0, 0, 255, 255} || !near(px(o, 1, 0), [4]uint8{128, 0, 127, 255}, 1) {
		t.Errorf("merge %v %v", px(o, 0, 0), px(o, 1, 0))
	}
}

func TestBlendModes(t *testing.T) {
	s := [4]uint8{255, 128, 0, 255}
	b := [4]uint8{64, 128, 255, 255}
	fs := [3]float64{1, 128.0 / 255, 0}
	fb := [3]float64{64.0 / 255, 128.0 / 255, 1}
	sep := map[BlendMode]func(b, s float64) float64{
		BlendMultiply:   func(b, s float64) float64 { return b * s },
		BlendScreen:     func(b, s float64) float64 { return b + s - b*s },
		BlendDarken:     math.Min,
		BlendLighten:    math.Max,
		BlendDifference: func(b, s float64) float64 { return math.Abs(b - s) },
		BlendExclusion:  func(b, s float64) float64 { return b + s - 2*b*s },
		BlendOverlay: func(b, s float64) float64 {
			if b <= 0.5 {
				return 2 * b * s
			}
			return 1 - 2*(1-b)*(1-s)
		},
		BlendHardLight: func(b, s float64) float64 {
			if s <= 0.5 {
				return 2 * b * s
			}
			return 1 - 2*(1-b)*(1-s)
		},
	}
	for mode, f := range sep {
		got := BlendPixel(mode, s, b)
		for i := 0; i < 3; i++ {
			want := f(fb[i], fs[i]) * 255
			if math.Abs(float64(got[i])-want) > 1.5 {
				t.Errorf("mode %d ch %d: got %d want %.1f", mode, i, got[i], want)
			}
		}
		if got[3] != 255 {
			t.Errorf("mode %d alpha %d", mode, got[3])
		}
	}
	// color-dodge / burn edge cases
	if v := blendSep(BlendColorDodge, 0, 1); v != 0 {
		t.Errorf("dodge(0,1)=%v", v)
	}
	if v := blendSep(BlendColorDodge, 0.5, 1); v != 1 {
		t.Errorf("dodge(.5,1)=%v", v)
	}
	if v := blendSep(BlendColorBurn, 1, 0); v != 1 {
		t.Errorf("burn(1,0)=%v", v)
	}
	if v := blendSep(BlendColorBurn, 0.5, 0); v != 0 {
		t.Errorf("burn(.5,0)=%v", v)
	}
	if v := blendSep(BlendSoftLight, 0.25, 1); math.Abs(v-0.5) > 1e-9 {
		t.Errorf("softlight(.25,1)=%v", v)
	}
	// non-separable: luminosity of gray source over coloured backdrop gives
	// lum == source lum; color mode keeps backdrop lum
	cb := [3]float64{0.8, 0.2, 0.1}
	cs := [3]float64{0.1, 0.5, 0.9}
	if l := lum(BlendColors(BlendLuminosity, cb, cs)); math.Abs(l-lum(cs)) > 1e-9 {
		t.Errorf("luminosity lum %v want %v", l, lum(cs))
	}
	if l := lum(BlendColors(BlendColor, cb, cs)); math.Abs(l-lum(cb)) > 1e-9 {
		t.Errorf("color lum %v want %v", l, lum(cb))
	}
	hs := BlendColors(BlendHue, cb, cs)
	if math.Abs(lum(hs)-lum(cb)) > 1e-9 || math.Abs(sat(hs)-sat(cb)) > 1e-9 {
		t.Errorf("hue: lum %v sat %v", lum(hs), sat(hs))
	}
	ss := BlendColors(BlendSaturation, cb, cs)
	if math.Abs(lum(ss)-lum(cb)) > 1e-9 || math.Abs(sat(ss)-sat(cs)) > 1e-9 {
		t.Errorf("saturation: lum %v sat %v want %v", lum(ss), sat(ss), sat(cs))
	}
	// gray source with saturation mode removes saturation
	gs := BlendColors(BlendSaturation, cb, [3]float64{0.5, 0.5, 0.5})
	if sat(gs) > 1e-9 {
		t.Errorf("saturation gray %v", gs)
	}
	// transparent source leaves backdrop unchanged; transparent backdrop gives source
	if BlendPixel(BlendMultiply, [4]uint8{}, b) != b || BlendPixel(BlendMultiply, s, [4]uint8{}) != s {
		t.Errorf("transparent handling")
	}
	// alpha compositing with partial alpha: multiply of half alphas
	got := BlendPixel(BlendMultiply, [4]uint8{128, 128, 128, 128}, [4]uint8{128, 128, 128, 128})
	// as=ab=.502, Cs=Cb=1 -> co = as(1-ab) + ab(1-as) + as*ab*1 = .749
	if !near(got, [4]uint8{191, 191, 191, 191}, 1) {
		t.Errorf("partial multiply %v", got)
	}
	img := Blend(solid(image.Rect(0, 0, 1, 1), s), solid(image.Rect(0, 0, 1, 1), b), image.Rect(0, 0, 1, 1), BlendNormal)
	if px(img, 0, 0) != s {
		t.Errorf("normal %v", px(img, 0, 0))
	}
}

func TestMorphology(t *testing.T) {
	r := image.Rect(0, 0, 20, 20)
	src := image.NewRGBA(r)
	sq := image.Rect(5, 5, 15, 15)
	for y := sq.Min.Y; y < sq.Max.Y; y++ {
		for x := sq.Min.X; x < sq.Max.X; x++ {
			i := src.PixOffset(x, y)
			copy(src.Pix[i:i+4], []uint8{255, 255, 255, 255})
		}
	}
	er := Morphology(src, r, Erode, 2, 1)
	di := Morphology(src, r, Dilate, 2, 1)
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			inE := image.Pt(x, y).In(image.Rect(7, 6, 13, 14))
			inD := image.Pt(x, y).In(image.Rect(3, 4, 17, 16))
			if (px(er, x, y)[3] == 255) != inE {
				t.Fatalf("erode wrong at %d,%d: %v", x, y, px(er, x, y))
			}
			if (px(di, x, y)[3] == 255) != inD {
				t.Fatalf("dilate wrong at %d,%d: %v", x, y, px(di, x, y))
			}
		}
	}
	cp := Morphology(src, r, Erode, 0, 0)
	if px(cp, 5, 5)[3] != 255 {
		t.Errorf("zero radius should pass through")
	}
	// large radius doesn't hang
	_ = Morphology(src, r, Dilate, 1<<30, 3)
}

func TestConvolveMatrix(t *testing.T) {
	r := image.Rect(0, 0, 5, 5)
	src := image.NewRGBA(r)
	i := src.PixOffset(2, 2)
	copy(src.Pix[i:i+4], []uint8{255, 255, 255, 255})
	// identity kernel
	k := []float64{0, 0, 0, 0, 1, 0, 0, 0, 0}
	o := ConvolveMatrix(src, r, 3, 3, k, 0, 0, 1, 1, EdgeDuplicate, false)
	if px(o, 2, 2) != [4]uint8{255, 255, 255, 255} || px(o, 1, 2)[3] != 0 {
		t.Errorf("identity convolve")
	}
	// shift kernel: weight at top-left (after 180° rotation samples bottom-right)
	k2 := []float64{1, 0, 0, 0, 0, 0, 0, 0, 0}
	o2 := ConvolveMatrix(src, r, 3, 3, k2, 1, 0, 1, 1, EdgeNone, false)
	if px(o2, 1, 1)[3] != 255 {
		t.Errorf("kernel not rotated 180: %v %v", px(o2, 1, 1), px(o2, 3, 3))
	}
	// box blur kernel default divisor
	box := []float64{1, 1, 1, 1, 1, 1, 1, 1, 1}
	o3 := ConvolveMatrix(src, r, 3, 3, box, 0, 0, 1, 1, EdgeNone, false)
	if !near(px(o3, 1, 1), [4]uint8{28, 28, 28, 28}, 1) {
		t.Errorf("box %v", px(o3, 1, 1))
	}
	// bad kernel length => passthrough
	o4 := ConvolveMatrix(src, r, 3, 3, box[:5], 0, 0, 1, 1, EdgeNone, false)
	if px(o4, 2, 2)[3] != 255 {
		t.Errorf("passthrough")
	}
}

func TestDisplacementMapAndOffsetTile(t *testing.T) {
	r := image.Rect(0, 0, 10, 10)
	src := image.NewRGBA(r)
	i := src.PixOffset(5, 5)
	copy(src.Pix[i:i+4], []uint8{255, 0, 0, 255})
	// neutral map (0.5) = identity
	neutral := solid(r, [4]uint8{128, 128, 128, 255})
	o := DisplacementMap(src, neutral, r, 10, ChannelR, ChannelG)
	if px(o, 5, 5)[3] != 255 {
		t.Errorf("neutral displacement moved pixel")
	}
	// map R=1 => dx = +scale/2
	m := solid(r, [4]uint8{255, 128, 0, 255})
	o = DisplacementMap(src, m, r, 4, ChannelR, ChannelG)
	if px(o, 3, 5)[3] != 255 {
		t.Errorf("displacement: expected source (5,5) at (3,5)")
	}
	off := Offset(src, r, 2.4, -1.6)
	if px(off, 7, 3)[3] != 255 {
		t.Errorf("offset")
	}
	tile := Tile(src, image.Rect(4, 4, 6, 6), image.Rect(0, 0, 10, 10))
	if px(tile, 1, 1)[3] != 255 || px(tile, 9, 9)[3] != 255 || px(tile, 0, 0)[3] != 0 {
		t.Errorf("tile %v %v %v", px(tile, 1, 1), px(tile, 9, 9), px(tile, 0, 0))
	}
	f := Flood(image.Rect(0, 0, 2, 2), color.NRGBA{255, 0, 0, 255}, 0.5)
	if !near(px(f, 1, 1), [4]uint8{128, 0, 0, 128}, 1) {
		t.Errorf("flood %v", px(f, 1, 1))
	}
}

func TestTurbulence(t *testing.T) {
	r := image.Rect(0, 0, 64, 64)
	p := TurbulenceParams{BaseFreqX: 0.05, BaseFreqY: 0.05, NumOctaves: 3, Seed: 2}
	a := Turbulence(r, p)
	b := Turbulence(r, p)
	var mean, sq float64
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatal("not deterministic")
		}
	}
	for i := 3; i < len(a.Pix); i += 4 {
		v := float64(a.Pix[i])
		mean += v
		sq += v * v
	}
	n := float64(len(a.Pix) / 4)
	mean /= n
	variance := sq/n - mean*mean
	if variance < 50 {
		t.Errorf("turbulence has little variance: mean %v var %v", mean, variance)
	}
	p.FractalNoise = true
	f := Turbulence(r, p)
	var fm float64
	for i := 3; i < len(f.Pix); i += 4 {
		fm += float64(f.Pix[i])
	}
	fm /= n
	if fm < 90 || fm > 165 {
		t.Errorf("fractal noise alpha mean %v, want ~128", fm)
	}
	p.Seed = 3
	c := Turbulence(r, p)
	same := true
	for i := range c.Pix {
		if c.Pix[i] != f.Pix[i] {
			same = false
			break
		}
	}
	if same {
		t.Errorf("seed has no effect")
	}
	// stitching: left and right columns of a tile should match the wrap
	p2 := TurbulenceParams{BaseFreqX: 0.1, BaseFreqY: 0.1, NumOctaves: 2, Seed: 1, Stitch: true, FractalNoise: true}
	s := Turbulence(image.Rect(0, 0, 40, 40), p2)
	p2.Tile = [4]float64{0, 0, 40, 40}
	s2 := Turbulence(image.Rect(40, 0, 41, 40), p2)
	diff := 0
	for y := 0; y < 40; y++ {
		d := int(px(s, 0, y)[3]) - int(px(s2, 40, y)[3])
		if d < 0 {
			d = -d
		}
		diff += d
	}
	if diff/40 > 3 {
		t.Errorf("stitching not continuous: avg diff %d", diff/40)
	}
}

func TestLinearRGBRoundTrip(t *testing.T) {
	r := image.Rect(0, 0, 256, 1)
	img := image.NewRGBA(r)
	for x := 0; x < 256; x++ {
		copy(img.Pix[x*4:x*4+4], []uint8{uint8(x), uint8(x), uint8(x), 255})
	}
	orig := append([]uint8(nil), img.Pix...)
	ToLinearRGB(img)
	if img.Pix[128*4] > 60 || img.Pix[128*4] < 50 { // 0.502 srgb -> 0.216 linear (55)
		t.Errorf("linear of 128 = %d", img.Pix[128*4])
	}
	ToSRGB(img)
	for x := 100; x < 256; x++ {
		d := int(img.Pix[x*4]) - int(orig[x*4])
		if d < -3 || d > 3 {
			t.Errorf("round trip %d -> %d", x, img.Pix[x*4])
		}
	}
}

func TestLighting(t *testing.T) {
	r := image.Rect(0, 0, 20, 20)
	flat := solid(r, [4]uint8{0, 0, 0, 255})
	// distant light straight overhead on flat surface: N.L = 1
	d := DiffuseLighting(flat, r, 1, 1, color.NRGBA{255, 255, 255, 255}, Light{Type: DistantLight, Elevation: 90})
	if !near(px(d, 10, 10), [4]uint8{255, 255, 255, 255}, 1) {
		t.Errorf("diffuse overhead %v", px(d, 10, 10))
	}
	d = DiffuseLighting(flat, r, 1, 1, color.NRGBA{255, 0, 0, 255}, Light{Type: DistantLight, Elevation: 30})
	if !near(px(d, 10, 10), [4]uint8{128, 0, 0, 255}, 1) {
		t.Errorf("diffuse 30deg %v", px(d, 10, 10))
	}
	s := SpecularLighting(flat, r, 1, 1, 1, color.NRGBA{255, 255, 255, 255}, Light{Type: DistantLight, Elevation: 90})
	if !near(px(s, 10, 10), [4]uint8{255, 255, 255, 255}, 1) {
		t.Errorf("specular %v", px(s, 10, 10))
	}
	// point light above centre: brightest at centre
	pl := DiffuseLighting(flat, r, 1, 1, color.NRGBA{255, 255, 255, 255}, Light{Type: PointLight, X: 10, Y: 10, Z: 10})
	if px(pl, 10, 10)[0] < px(pl, 0, 0)[0] {
		t.Errorf("point light falloff wrong")
	}
	// spot with narrow cone: outside cone dark
	sp := DiffuseLighting(flat, r, 1, 1, color.NRGBA{255, 255, 255, 255}, Light{Type: SpotLight, X: 10, Y: 10, Z: 10, PointsAtX: 10, PointsAtY: 10, PointsAtZ: 0, HasCone: true, LimitingConeAngle: 10})
	if px(sp, 10, 10)[0] < 200 || px(sp, 0, 0)[0] != 0 {
		t.Errorf("spot %v %v", px(sp, 10, 10), px(sp, 0, 0))
	}
	// a bump tilts normals
	bump := image.NewRGBA(r)
	for x := 10; x < 20; x++ {
		for y := 0; y < 20; y++ {
			bump.Pix[bump.PixOffset(x, y)+3] = 255
		}
	}
	b := DiffuseLighting(bump, r, 5, 1, color.NRGBA{255, 255, 255, 255}, Light{Type: DistantLight, Azimuth: 0, Elevation: 45})
	if px(b, 9, 10)[0] >= px(b, 5, 10)[0] {
		t.Errorf("step edge facing away from light should be darker: %v vs %v", px(b, 9, 10), px(b, 5, 10))
	}
}

func TestDropShadow(t *testing.T) {
	r := image.Rect(0, 0, 40, 40)
	src := image.NewRGBA(r)
	for y := 10; y < 20; y++ {
		for x := 10; x < 20; x++ {
			copy(src.Pix[src.PixOffset(x, y):], []uint8{0, 255, 0, 255})
		}
	}
	o := DropShadow(src, r, 10, 10, 0, color.NRGBA{0, 0, 0, 255})
	if px(o, 15, 15) != [4]uint8{0, 255, 0, 255} || px(o, 25, 25) != [4]uint8{0, 0, 0, 255} || px(o, 5, 5)[3] != 0 {
		t.Errorf("drop shadow %v %v %v", px(o, 15, 15), px(o, 25, 25), px(o, 5, 5))
	}
	o = DropShadow(src, r, 5, 5, 3, color.NRGBA{0, 0, 0, 128})
	if v := px(o, 29, 22)[3]; v == 0 || v > 128 {
		t.Errorf("blurred shadow alpha %d", v)
	}
}

func TestLimits(t *testing.T) {
	huge := image.Rect(0, 0, 1<<20, 1<<20)
	if !Flood(huge, color.NRGBA{1, 2, 3, 4}, 1).Bounds().Empty() {
		t.Errorf("huge flood should be empty")
	}
	if !GaussianBlur(nil, image.Rectangle{}, 3, 3, EdgeNone).Bounds().Empty() {
		t.Errorf("empty")
	}
	// NaN/Inf parameters must not panic
	r := image.Rect(0, 0, 8, 8)
	src := solid(r, [4]uint8{10, 20, 30, 255})
	_ = GaussianBlur(src, r, math.NaN(), math.Inf(1), EdgeWrap)
	_ = Offset(src, r, math.Inf(1), math.NaN())
	_ = Turbulence(r, TurbulenceParams{BaseFreqX: math.NaN(), NumOctaves: 1000})
	_ = Turbulence(r, TurbulenceParams{BaseFreqX: 1e300, BaseFreqY: 1e300, NumOctaves: 3, Seed: math.Inf(-1)})
	_ = ColorMatrix(src, r, [20]float64{math.NaN()})
	_ = DisplacementMap(src, src, r, math.Inf(1), ChannelA, 99)
	_ = GaussianBlur(src, r, 1e9, 1e9, EdgeDuplicate)
}

func BenchmarkGaussianBlur(b *testing.B) {
	r := image.Rect(0, 0, 512, 512)
	src := solid(r, [4]uint8{100, 100, 100, 200})
	for i := 0; i < b.N; i++ {
		GaussianBlur(src, r, 10, 10, EdgeNone)
	}
}
