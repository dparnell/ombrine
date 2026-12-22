// Command gfxdemo renders a showcase of the gfx and gfx/text packages to a PNG.
//
//	go run ./gfx/cmd/gfxdemo -o demo.png
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"time"

	"browser/gfx"
	"browser/gfx/text"
	"browser/internal/geom"
)

func nrgba(r, g, b, a uint8) color.NRGBA { return color.NRGBA{r, g, b, a} }

var (
	white = nrgba(255, 255, 255, 255)
	ink   = nrgba(30, 30, 40, 255)
	grey  = nrgba(120, 120, 130, 255)
)

type demo struct {
	c  *gfx.Canvas
	db *text.FontDB
}

func main() {
	out := flag.String("o", "demo.png", "output PNG path")
	flag.Parse()
	const W, H = 1280, 1000
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	d := &demo{c: gfx.NewCanvas(img), db: text.NewFontDB()}
	start := time.Now()
	d.c.FillRect(geom.RectXYWH(0, 0, W, H), nrgba(246, 246, 242, 255))

	panels := []struct {
		title string
		fn    func()
	}{
		{"Shapes & fill rules", d.shapes},
		{"Strokes: caps, joins, dashes", d.strokes},
		{"Gradients", d.gradients},
		{"Patterns & images", d.patterns},
		{"Text", d.text},
		{"Clipping", d.clipping},
		{"Blend modes", d.blends},
		{"Porter-Duff (canvas semantics)", d.porterDuff},
		{"Shadows, layers, masks", d.effects},
	}
	pw, ph := 420.0, 320.0
	for i, p := range panels {
		x := 10 + float64(i%3)*(pw+5)
		y := 10 + float64(i/3)*(ph+5)
		d.c.Save()
		d.c.Translate(x, y)
		d.c.FillRect(geom.RectXYWH(0, 0, pw, ph), white)
		d.c.StrokeRect(geom.RectXYWH(0.5, 0.5, pw-1, ph-1), gfx.StrokeStyle{Width: 1}, nrgba(200, 200, 205, 255))
		d.label(p.title, 10, 20, 14, true)
		d.c.ClipRect(geom.RectXYWH(0, 0, pw, ph))
		d.c.Translate(0, 28)
		p.fn()
		d.c.Restore()
	}
	elapsed := time.Since(start)
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f.Close()
	fmt.Printf("wrote %s (%dx%d) in %v\n", *out, W, H, elapsed)
}

func (d *demo) font(families []string, weight int, style text.Style) text.Face {
	return d.db.Match(families, weight, style, 100)
}

func (d *demo) label(s string, x, y, size float64, bold bool) {
	w := 400
	if bold {
		w = 700
	}
	f := d.font([]string{"DejaVu Sans", "sans-serif"}, w, text.StyleNormal)
	text.DrawText(d.c, text.Shape(f, size, s, text.ShapeOptions{}), geom.Pt(x, y), ink)
}

func star(cx, cy, r float64, n int) *gfx.Path {
	p := &gfx.Path{}
	for i := 0; i < n; i++ {
		a := -math.Pi/2 + float64(i)*2*math.Pi*2/float64(n)
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return p
}

func (d *demo) shapes() {
	c := d.c
	c.Fill(star(60, 70, 50, 5), gfx.NonZero, nrgba(220, 60, 60, 255))
	c.Fill(star(170, 70, 50, 5), gfx.EvenOdd, nrgba(60, 100, 220, 255))
	d.label("nonzero", 35, 140, 11, false)
	d.label("evenodd", 145, 140, 11, false)

	rr := &gfx.Path{}
	rr.RoundRect(240, 20, 160, 100, gfx.CornerRadii{{X: 40, Y: 20}, {X: 10, Y: 10}, {X: 50, Y: 50}, {X: 0, Y: 0}})
	c.Fill(rr, gfx.NonZero, nrgba(80, 170, 120, 255))
	d.label("per-corner elliptical radii", 245, 140, 11, false)

	e := &gfx.Path{}
	e.Ellipse(70, 210, 55, 30, math.Pi/6, 0, 2*math.Pi, false)
	c.Fill(e, gfx.NonZero, nrgba(240, 170, 40, 255))

	// SVG arcs: the four flag combinations between two points
	cols := []color.NRGBA{nrgba(220, 60, 60, 200), nrgba(60, 160, 60, 200), nrgba(60, 100, 220, 200), nrgba(200, 120, 0, 200)}
	for i, fl := range [][2]bool{{false, false}, {false, true}, {true, false}, {true, true}} {
		p := &gfx.Path{}
		p.MoveTo(190, 200)
		p.ArcToSVG(40, 30, 0, fl[0], fl[1], 240, 230)
		c.Stroke(p, gfx.StrokeStyle{Width: 3, Cap: gfx.RoundCap}, cols[i])
	}
	d.label("SVG arc flags", 180, 285, 11, false)

	// canvas arcs: pie and ccw arc
	pie := &gfx.Path{}
	pie.MoveTo(340, 210)
	pie.Arc(340, 210, 50, -math.Pi/2, math.Pi/3, false)
	pie.Close()
	c.Fill(pie, gfx.NonZero, nrgba(150, 80, 200, 255))
	arc := &gfx.Path{}
	arc.Arc(340, 210, 60, -math.Pi/2, math.Pi/3, true)
	c.Stroke(arc, gfx.StrokeStyle{Width: 4}, nrgba(150, 80, 200, 120))
	// arcTo rounded corner
	at := &gfx.Path{}
	at.MoveTo(20, 280)
	at.ArcTo(120, 280, 120, 250, 20)
	at.LineTo(120, 250)
	c.Stroke(at, gfx.StrokeStyle{Width: 2}, ink)
}

func (d *demo) strokes() {
	c := d.c
	caps := []gfx.LineCap{gfx.ButtCap, gfx.RoundCap, gfx.SquareCap}
	for i, cp := range caps {
		y := 20 + float64(i)*28
		p := &gfx.Path{}
		p.MoveTo(30, y)
		p.LineTo(150, y)
		c.Stroke(p, gfx.StrokeStyle{Width: 16, Cap: cp}, nrgba(60, 100, 220, 255))
		c.Stroke(p, gfx.StrokeStyle{Width: 1}, nrgba(255, 255, 255, 255))
	}
	joins := []gfx.LineJoin{gfx.MiterJoin, gfx.RoundJoin, gfx.BevelJoin}
	for i, j := range joins {
		x := 190 + float64(i)*75
		p := &gfx.Path{}
		p.MoveTo(x, 80)
		p.LineTo(x+25, 15)
		p.LineTo(x+50, 80)
		c.Stroke(p, gfx.StrokeStyle{Width: 14, Join: j}, nrgba(220, 80, 60, 255))
	}
	// dashes on a curve and closed path
	cv := &gfx.Path{}
	cv.MoveTo(20, 150)
	cv.CubicTo(100, 90, 160, 210, 240, 130)
	c.Stroke(cv, gfx.StrokeStyle{Width: 5, Dash: []float64{18, 8, 2, 8}, Cap: gfx.RoundCap}, nrgba(40, 150, 90, 255))
	cr := &gfx.Path{}
	cr.Circle(320, 145, 35)
	c.Stroke(cr, gfx.StrokeStyle{Width: 6, Dash: []float64{12, 6}, DashOffset: 3}, nrgba(150, 80, 200, 255))
	// dotted line from zero-length dashes
	dl := &gfx.Path{}
	dl.MoveTo(20, 200)
	dl.LineTo(240, 200)
	c.Stroke(dl, gfx.StrokeStyle{Width: 6, Dash: []float64{0, 12}, Cap: gfx.RoundCap}, ink)
	// hairlines and thin strokes
	for i := 0; i < 8; i++ {
		w := 0.25 + float64(i)*0.25
		p := &gfx.Path{}
		x := 20 + float64(i)*14
		p.MoveTo(x, 220)
		p.LineTo(x+30, 280)
		c.Stroke(p, gfx.StrokeStyle{Width: w}, ink)
	}
	// stroke under non-uniform transform
	c.Save()
	c.Translate(300, 245)
	c.Scale(3, 1)
	sq := &gfx.Path{}
	sq.Circle(0, 0, 18)
	c.Stroke(sq, gfx.StrokeStyle{Width: 4}, nrgba(220, 120, 0, 255))
	c.Restore()
	// miter limit
	ml := &gfx.Path{}
	ml.MoveTo(170, 280)
	ml.LineTo(200, 230)
	ml.LineTo(230, 280)
	c.Stroke(ml, gfx.StrokeStyle{Width: 6, Join: gfx.MiterJoin, MiterLimit: 1.5}, grey)
}

func stops(g *gfx.Gradient, cols ...color.NRGBA) {
	for i, col := range cols {
		g.AddColorStop(float64(i)/float64(len(cols)-1), col)
	}
}

func (d *demo) gradients() {
	c := d.c
	lg := gfx.NewLinearGradient(20, 0, 400, 0)
	stops(&lg.Gradient, nrgba(255, 0, 0, 255), nrgba(255, 200, 0, 255), nrgba(0, 180, 80, 255), nrgba(0, 120, 255, 255), nrgba(160, 0, 200, 255))
	c.FillRect(geom.RectXYWH(20, 10, 380, 40), lg)

	rg := gfx.NewRadialGradient(80, 110, 5, 90, 125, 60)
	stops(&rg.Gradient, white, nrgba(255, 120, 0, 255), nrgba(120, 0, 0, 255))
	p := &gfx.Path{}
	p.Circle(90, 125, 60)
	c.Fill(p, gfx.NonZero, rg)

	// focal circle outside: cone
	rg2 := gfx.NewRadialGradient(180, 125, 10, 260, 125, 40)
	stops(&rg2.Gradient, nrgba(0, 80, 200, 255), nrgba(0, 200, 200, 255))
	c.FillRect(geom.RectXYWH(160, 70, 130, 110), rg2)

	cg := gfx.NewConicGradient(0, 350, 125)
	stops(&cg.Gradient, nrgba(255, 0, 0, 255), nrgba(255, 255, 0, 255), nrgba(0, 255, 0, 255), nrgba(0, 255, 255, 255), nrgba(0, 0, 255, 255), nrgba(255, 0, 255, 255), nrgba(255, 0, 0, 255))
	cp := &gfx.Path{}
	cp.Circle(350, 125, 50)
	c.Fill(cp, gfx.NonZero, cg)

	for i, sp := range []gfx.Spread{gfx.SpreadPad, gfx.SpreadRepeat, gfx.SpreadReflect} {
		g := gfx.NewLinearGradient(0, 0, 30, 0)
		g.Spread = sp
		g.Transform = geom.Translate(20+float64(i)*130+45, 225).Mul(geom.Rotate(0.3))
		stops(&g.Gradient, nrgba(30, 30, 120, 255), nrgba(240, 240, 255, 255))
		c.FillRect(geom.RectXYWH(20+float64(i)*130, 200, 120, 50), g)
	}
	d.label("pad", 60, 270, 11, false)
	d.label("repeat", 185, 270, 11, false)
	d.label("reflect", 315, 270, 11, false)
}

func checker(n, cell int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			o := img.PixOffset(x, y)
			if (x/cell+y/cell)%2 == 0 {
				copy(img.Pix[o:], []uint8{230, 90, 40, 255})
			} else {
				copy(img.Pix[o:], []uint8{40, 60, 120, 255})
			}
		}
	}
	return img
}

func photo(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)/float64(n), float64(y)/float64(n)
			r := 0.5 + 0.5*math.Sin(fx*12+fy*3)
			g := 0.5 + 0.5*math.Sin(fy*9-fx*4)
			b := 0.5 + 0.5*math.Cos((fx-0.5)*(fy-0.5)*60)
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(r*255), uint8(g*255), uint8(b*255), 255
		}
	}
	return img
}

func (d *demo) patterns() {
	c := d.c
	pat := gfx.NewPattern(checker(16, 8), gfx.Repeat)
	pat.Transform = geom.Rotate(0.4)
	p := &gfx.Path{}
	p.RoundRect(20, 10, 160, 110, gfx.UniformRadii(16))
	c.Fill(p, gfx.NonZero, pat)

	small := checker(8, 2)
	c.DrawImage(small, geom.RectXYWH(0, 0, 8, 8), geom.RectXYWH(200, 10, 80, 80), false)
	c.DrawImage(small, geom.RectXYWH(0, 0, 8, 8), geom.RectXYWH(300, 10, 80, 80), true)
	d.label("nearest", 215, 105, 11, false)
	d.label("bilinear", 315, 105, 11, false)

	ph := photo(256)
	c.Save()
	c.Translate(90, 210)
	c.Rotate(-0.25)
	c.DrawImageFilter(ph, geom.RectXYWH(0, 0, 256, 256), geom.RectXYWH(-60, -60, 120, 120), gfx.FilterBicubic)
	c.Restore()
	// strong downscale uses mipmaps
	c.DrawImage(checker(512, 1), geom.RectXYWH(0, 0, 512, 512), geom.RectXYWH(200, 140, 64, 64), true)
	d.label("512→64 mip", 195, 220, 11, false)
	px := gfx.NewPattern(checker(12, 6), gfx.RepeatX)
	c.FillRect(geom.RectXYWH(290, 140, 110, 60), px)
	d.label("repeat-x", 310, 220, 11, false)
	c.SetGlobalAlpha(0.5)
	c.DrawImage(ph, geom.RectXYWH(64, 64, 128, 128), geom.RectXYWH(200, 230, 200, 50), true)
	c.SetGlobalAlpha(1)
}

func (d *demo) text() {
	c := d.c
	y := 22.0
	for _, f := range []struct {
		fam    []string
		w      int
		st     text.Style
		size   float64
		sample string
	}{
		{[]string{"serif"}, 400, text.StyleNormal, 20, "Serif: Hamburgefonstiv"},
		{[]string{"sans-serif"}, 700, text.StyleNormal, 18, "Sans Bold: AVATAR Wolf"},
		{[]string{"monospace"}, 400, text.StyleNormal, 15, "Mono: fn(x) => x*2;"},
		{[]string{"Go"}, 400, text.StyleItalic, 17, "Go Italic: quick brown fox"},
		{[]string{"Go Mono"}, 400, text.StyleNormal, 14, "Go Mono 0O1lI {}"},
		{[]string{"Lato"}, 900, text.StyleOblique, 17, "Lato heavy, oblique"},
		{[]string{"Go Smallcaps"}, 700, text.StyleItalic, 16, "Synthetic bold Smallcaps"},
	} {
		face := d.font(f.fam, f.w, f.st)
		text.DrawText(c, text.Shape(face, f.size, f.sample, text.ShapeOptions{}), geom.Pt(12, y), ink)
		y += f.size * 1.3
	}
	sans := d.font([]string{"sans-serif"}, 400, text.StyleNormal)
	text.DrawText(c, text.Shape(sans, 15, "Fallback: Ωμέγα Кириллица 日本語 ✓ ★", text.ShapeOptions{}), geom.Pt(12, y), nrgba(40, 90, 160, 255))
	y += 22
	sizes := []float64{8, 9, 10, 11, 12, 13, 14}
	x := 12.0
	for _, s := range sizes {
		run := text.Shape(sans, s, fmt.Sprintf("%gpx", s), text.ShapeOptions{})
		text.DrawText(c, run, geom.Pt(x, y), ink)
		x += run.Width() + 6
	}
	// rotated, gradient-filled, stroked
	big := d.font([]string{"DejaVu Serif", "serif"}, 700, text.StyleNormal)
	g := gfx.NewLinearGradient(260, 0, 400, 0)
	stops(&g.Gradient, nrgba(230, 40, 80, 255), nrgba(40, 80, 230, 255))
	c.Save()
	c.Translate(300, 260)
	c.Rotate(-0.5)
	text.DrawText(c, text.Shape(big, 30, "Rotated", text.ShapeOptions{}), geom.Pt(0, 0), g)
	c.Restore()
	run := text.Shape(big, 40, "Outline", text.ShapeOptions{LetterSpacing: 2})
	text.StrokeText(c, run, geom.Pt(12, 278), gfx.StrokeStyle{Width: 1.2, Join: gfx.RoundJoin}, nrgba(200, 60, 40, 255))
}

func (d *demo) clipping() {
	c := d.c
	c.Save()
	clip := star(100, 130, 100, 5)
	c.ClipPath(clip, gfx.NonZero)
	for i := 0; i < 20; i++ {
		col := nrgba(uint8(40+i*10), uint8(100+i*5), uint8(220-i*8), 255)
		c.FillRect(geom.RectXYWH(float64(i)*12, 0, 6, 280), col)
	}
	c.Restore()
	c.Save()
	ct := &gfx.Path{}
	ct.Circle(300, 100, 70)
	c.ClipPath(ct, gfx.NonZero)
	c.ClipRect(geom.RectXYWH(250.5, 20, 200, 200))
	rg := gfx.NewRadialGradient(300, 100, 0, 300, 100, 70)
	stops(&rg.Gradient, nrgba(255, 240, 0, 255), nrgba(255, 60, 0, 255))
	c.FillRect(geom.RectXYWH(0, 0, 420, 300), rg)
	c.Restore()
	d.label("circle ∩ rect clip", 250, 195, 11, false)
	// even-odd clip with text
	c.Save()
	ring := &gfx.Path{}
	ring.Circle(320, 245, 40)
	ring.Circle(320, 245, 22)
	c.ClipPath(ring, gfx.EvenOdd)
	c.FillRect(geom.RectXYWH(270, 195, 100, 100), nrgba(40, 160, 100, 255))
	c.Restore()
}

func (d *demo) blendPanel(ops []gfx.CompositeOp, cols int) {
	c := d.c
	cell := 400.0 / float64(cols)
	for i, op := range ops {
		x := 10 + float64(i%cols)*cell
		y := float64(i/cols) * 70
		c.Save()
		c.Translate(x, y)
		// backdrop: gradient bar
		bg := gfx.NewLinearGradient(0, 0, cell-10, 0)
		stops(&bg.Gradient, nrgba(250, 200, 30, 255), nrgba(30, 140, 220, 255))
		c.PushLayer(1) // isolate so unbounded ops only affect this cell
		c.FillRect(geom.RectXYWH(0, 0, cell-10, 40), bg)
		c.SetCompositeOp(op)
		cp := &gfx.Path{}
		cp.Circle((cell-10)/2, 25, 20)
		c.Fill(cp, gfx.NonZero, nrgba(220, 40, 120, 220))
		c.SetCompositeOp(gfx.SourceOver)
		c.PopLayer()
		c.Restore()
		d.label(op.String(), x, y+60, 9, false)
	}
}

func (d *demo) blends() {
	d.blendPanel([]gfx.CompositeOp{gfx.Multiply, gfx.Screen, gfx.Overlay, gfx.Darken, gfx.Lighten, gfx.ColorDodge,
		gfx.ColorBurn, gfx.HardLight, gfx.SoftLight, gfx.Difference, gfx.Exclusion, gfx.Hue, gfx.Saturation, gfx.Color, gfx.Luminosity, gfx.SourceOver}, 4)
}

func (d *demo) porterDuff() {
	ops := []gfx.CompositeOp{gfx.SourceOver, gfx.SourceIn, gfx.SourceOut, gfx.SourceAtop, gfx.DestinationOver, gfx.DestinationIn,
		gfx.DestinationOut, gfx.DestinationAtop, gfx.Lighter, gfx.Copy, gfx.Xor}
	c := d.c
	cell := 100.0
	for i, op := range ops {
		x := 10 + float64(i%4)*cell
		y := float64(i/4) * 90
		c.Save()
		c.Translate(x, y)
		c.ClipRect(geom.RectXYWH(0, 0, 90, 70))
		c.PushLayer(1)
		c.FillRect(geom.RectXYWH(10, 5, 45, 45), nrgba(30, 120, 220, 255))
		c.SetCompositeOp(op)
		cp := &gfx.Path{}
		cp.Circle(55, 45, 24)
		c.Fill(cp, gfx.NonZero, nrgba(230, 60, 60, 255))
		c.PopLayer()
		c.Restore()
		d.label(op.String(), x, y+82, 9, false)
	}
}

func (d *demo) effects() {
	c := d.c
	c.Save()
	c.SetShadow(gfx.Shadow{OffsetX: 6, OffsetY: 8, Blur: 10, Color: nrgba(0, 0, 0, 140)})
	rr := &gfx.Path{}
	rr.RoundRect(20, 20, 110, 70, gfx.UniformRadii(12))
	c.Fill(rr, gfx.NonZero, nrgba(80, 160, 240, 255))
	big := d.font([]string{"sans-serif"}, 700, text.StyleNormal)
	c.SetShadow(gfx.Shadow{OffsetX: 2, OffsetY: 2, Blur: 3, Color: nrgba(200, 0, 0, 200)})
	text.DrawText(c, text.Shape(big, 26, "Shadow", text.ShapeOptions{}), geom.Pt(160, 60), nrgba(40, 40, 40, 255))
	c.Restore()

	// group opacity vs per-shape alpha
	c.PushLayer(0.5)
	for i := 0; i < 3; i++ {
		p := &gfx.Path{}
		p.Circle(60+float64(i)*30, 160, 28)
		c.Fill(p, gfx.NonZero, nrgba(220, 60, 60, 255))
	}
	c.PopLayer()
	d.label("layer 50%", 40, 210, 11, false)
	c.SetGlobalAlpha(0.5)
	for i := 0; i < 3; i++ {
		p := &gfx.Path{}
		p.Circle(210+float64(i)*30, 160, 28)
		c.Fill(p, gfx.NonZero, nrgba(220, 60, 60, 255))
	}
	c.SetGlobalAlpha(1)
	d.label("per-shape 50%", 195, 210, 11, false)

	// luminance mask: radial white→black gradient
	t := c.Transform()
	mr := geom.RectXYWH(20, 220, 380, 60)
	dev := t.TransformRect(mr)
	mb := image.Rect(int(dev.Min.X), int(dev.Min.Y), int(dev.Max.X), int(dev.Max.Y))
	mimg := image.NewRGBA(mb)
	mc := gfx.NewCanvas(mimg)
	mc.SetTransform(t)
	mg := gfx.NewLinearGradient(20, 0, 400, 0)
	stops(&mg.Gradient, nrgba(0, 0, 0, 255), white, nrgba(0, 0, 0, 255))
	mc.FillRect(mr, mg)
	c.PushMask(gfx.LuminanceToAlpha(mimg))
	c.FillRect(mr, gfx.NewPattern(checker(20, 10), gfx.Repeat))
	c.PopMask()
}
