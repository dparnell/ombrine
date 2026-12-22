// Command canvasdemo renders a showcase of the canvas package (charts, text,
// compositing, shadows, patterns, ImageData effects, transforms, filters)
// into a PNG file.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"

	"browser/canvas"
	"browser/internal/geom"
)

const (
	panelW = 400
	panelH = 300
	cols   = 3
	rows   = 3
)

func main() {
	out := flag.String("o", "/tmp/claude-1000/s/968943146601/scratchpad/canvas.png", "output PNG path")
	flag.Parse()
	c := canvas.NewContext2D(panelW*cols, panelH*rows, nil, canvas.DefaultOptions())
	c.SetFillStyleString("#f4f5f7")
	c.FillRect(0, 0, panelW*cols, panelH*rows)

	panels := []struct {
		title string
		draw  func(c *canvas.Context2D)
	}{
		{"Bar chart + gradients", barChart},
		{"Line chart + dashes", lineChart},
		{"Pie / arcs / conic", pieChart},
		{"Text: align, baseline, metrics", textPanel},
		{"Compositing & blend modes", compositing},
		{"Shadows & roundRect", shadows},
		{"Patterns & clipping", patterns},
		{"ImageData effects", imageData},
		{"Transforms, Path2D & filters", transforms},
	}
	for i, p := range panels {
		x, y := float64(i%cols*panelW), float64(i/cols*panelH)
		c.Save()
		c.Translate(x, y)
		c.SetFillStyleString("#fff")
		c.SetShadowColor("rgba(0,0,0,0.15)")
		c.SetShadowBlur(6)
		c.SetShadowOffsetY(2)
		c.BeginPath()
		c.RoundRect(8, 8, panelW-16, panelH-16, canvas.R(10))
		c.Fill(canvas.NonZero)
		c.SetShadowColor("transparent")
		c.SetFillStyleString("#223")
		c.SetFont("bold 15px sans-serif")
		c.SetTextBaseline("top")
		c.FillText(p.title, 20, 18)
		c.BeginPath()
		c.Rect(8, 40, panelW-16, panelH-48)
		c.Clip(canvas.NonZero)
		c.Translate(0, 40)
		c.SetTextBaseline("alphabetic")
		c.SetFont("12px sans-serif")
		p.draw(c)
		c.Restore()
	}
	if err := os.WriteFile(*out, c.ToPNG(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", *out)
}

var palette = []string{"#4e79a7", "#f28e2b", "#e15759", "#76b7b2", "#59a14f", "#edc948", "#b07aa1"}

func barChart(c *canvas.Context2D) {
	data := []float64{42, 75, 58, 90, 33, 66}
	labels := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	x0, y0, h := 50.0, 220.0, 180.0
	c.SetStrokeStyleString("#ccd")
	c.SetLineWidth(1)
	c.SetFillStyleString("#667")
	c.SetTextAlign("right")
	c.SetTextBaseline("middle")
	for v := 0; v <= 100; v += 25 {
		y := y0 - float64(v)/100*h
		c.BeginPath()
		c.MoveTo(x0, math.Round(y)+0.5)
		c.LineTo(370, math.Round(y)+0.5)
		c.Stroke()
		c.FillText(fmt.Sprint(v), x0-6, y)
	}
	c.SetTextAlign("center")
	c.SetTextBaseline("top")
	for i, v := range data {
		bx := x0 + 12 + float64(i)*52
		by := y0 - v/100*h
		g, _ := c.CreateLinearGradient(0, by, 0, y0)
		g.AddColorStop(0, palette[i%len(palette)])
		g.AddColorStop(1, "rgba(255,255,255,0.6)")
		c.SetFillStyleGradient(g)
		c.BeginPath()
		c.RoundRect(bx, by, 36, y0-by, canvas.R(6), canvas.R(6), canvas.R(0), canvas.R(0))
		c.Fill(canvas.NonZero)
		c.SetFillStyleString("#445")
		c.FillText(labels[i], bx+18, y0+6)
		c.FillText(fmt.Sprint(v), bx+18, by-16)
	}
}

func lineChart(c *canvas.Context2D) {
	series := [][]float64{
		{20, 35, 30, 55, 48, 70, 65, 85},
		{60, 50, 58, 40, 45, 30, 38, 25},
	}
	x0, y0, w, h := 40.0, 220.0, 330.0, 180.0
	c.SetStrokeStyleString("#bbc")
	c.SetLineDash([]float64{4, 4})
	for i := 0; i <= 4; i++ {
		y := y0 - float64(i)/4*h
		c.BeginPath()
		c.MoveTo(x0, y)
		c.LineTo(x0+w, y)
		c.Stroke()
	}
	c.SetLineDash(nil)
	for si, s := range series {
		col := palette[si*2]
		pt := func(i int) (float64, float64) { return x0 + float64(i)/float64(len(s)-1)*w, y0 - s[i]/100*h }
		// area fill
		c.BeginPath()
		c.MoveTo(x0, y0)
		for i := range s {
			c.LineTo(pt(i))
		}
		c.LineTo(x0+w, y0)
		c.ClosePath()
		g, _ := c.CreateLinearGradient(0, y0-h, 0, y0)
		g.AddColorStop(0, col)
		g.AddColorStop(1, "rgba(255,255,255,0)")
		c.SetGlobalAlpha(0.35)
		c.SetFillStyleGradient(g)
		c.Fill(canvas.NonZero)
		c.SetGlobalAlpha(1)
		// smooth line via quadratic midpoints
		c.BeginPath()
		x, y := pt(0)
		c.MoveTo(x, y)
		for i := 1; i < len(s)-1; i++ {
			ax, ay := pt(i)
			bx, by := pt(i + 1)
			c.QuadraticCurveTo(ax, ay, (ax+bx)/2, (ay+by)/2)
		}
		c.LineTo(pt(len(s) - 1))
		c.SetStrokeStyleString(col)
		c.SetLineWidth(3)
		c.SetLineJoin("round")
		c.SetLineCap("round")
		c.Stroke()
		c.SetFillStyleString("#fff")
		c.SetLineWidth(2)
		for i := range s {
			x, y := pt(i)
			c.BeginPath()
			c.Arc(x, y, 4, 0, 2*math.Pi, false)
			c.Fill(canvas.NonZero)
			c.Stroke()
		}
	}
	c.SetLineWidth(1)
	c.SetFillStyleString("#556")
	c.FillText("dashed grid · quadratic curves · gradient area", x0, 245)
}

func pieChart(c *canvas.Context2D) {
	data := []float64{30, 22, 18, 15, 15}
	total := 0.0
	for _, v := range data {
		total += v
	}
	cx, cy, r := 110.0, 125.0, 85.0
	a := -math.Pi / 2
	c.SetTextAlign("center")
	c.SetTextBaseline("middle")
	c.SetFont("bold 12px sans-serif")
	for i, v := range data {
		sweep := v / total * 2 * math.Pi
		mid := a + sweep/2
		off := 0.0
		if i == 0 {
			off = 10
		}
		ox, oy := math.Cos(mid)*off, math.Sin(mid)*off
		c.BeginPath()
		c.MoveTo(cx+ox, cy+oy)
		c.Arc(cx+ox, cy+oy, r, a, a+sweep, false)
		c.ClosePath()
		c.SetFillStyleString(palette[i])
		c.Fill(canvas.NonZero)
		c.SetStrokeStyleString("#fff")
		c.SetLineWidth(2)
		c.Stroke()
		c.SetFillStyleString("#fff")
		c.FillText(fmt.Sprintf("%.0f%%", v/total*100), cx+ox+math.Cos(mid)*r*0.62, cy+oy+math.Sin(mid)*r*0.62)
		a += sweep
	}
	// conic gradient donut
	g, _ := c.CreateConicGradient(0, 300, 125)
	for i, col := range []string{"#e15759", "#edc948", "#59a14f", "#4e79a7", "#b07aa1", "#e15759"} {
		g.AddColorStop(float64(i)/5, col)
	}
	c.SetFillStyleGradient(g)
	c.BeginPath()
	c.Arc(300, 125, 70, 0, 2*math.Pi, false)
	c.Arc(300, 125, 40, 0, 2*math.Pi, true)
	c.Fill(canvas.NonZero)
	// ellipse with rotation
	c.SetStrokeStyleString("#333")
	c.SetLineWidth(1.5)
	c.BeginPath()
	c.Ellipse(300, 125, 85, 25, -math.Pi/6, 0, 2*math.Pi, false)
	c.Stroke()
	c.SetFillStyleString("#333")
	c.SetFont("12px sans-serif")
	c.FillText("conic gradient · rotated ellipse", 300, 225)
}

func textPanel(c *canvas.Context2D) {
	c.SetStrokeStyleString("#e15759")
	c.SetLineWidth(1)
	c.BeginPath()
	c.MoveTo(200, 0)
	c.LineTo(200, 120)
	c.Stroke()
	c.SetFont("16px serif")
	c.SetFillStyleString("#223")
	for i, al := range []string{"left", "center", "right"} {
		c.SetTextAlign(al)
		c.FillText("align="+al, 200, 22+float64(i)*22)
	}
	// baselines
	c.SetTextAlign("left")
	c.BeginPath()
	c.MoveTo(10, 105.5)
	c.LineTo(390, 105.5)
	c.Stroke()
	c.SetFont("13px sans-serif")
	x := 12.0
	for _, bl := range []string{"top", "hanging", "middle", "alphabetic", "ideographic", "bottom"} {
		c.SetTextBaseline(bl)
		c.FillText(bl, x, 105)
		x += c.MeasureText(bl).Width + 10
	}
	c.SetTextBaseline("alphabetic")
	// metrics box
	c.SetFont("italic bold 44px serif")
	word := "Glyph"
	m := c.MeasureText(word)
	bx, by := 30.0, 185.0
	c.SetFillStyleString("rgba(78,121,167,0.15)")
	c.FillRect(bx-m.ActualBoundingBoxLeft, by-m.ActualBoundingBoxAscent, m.ActualBoundingBoxLeft+m.ActualBoundingBoxRight, m.ActualBoundingBoxAscent+m.ActualBoundingBoxDescent)
	c.SetStrokeStyleString("rgba(225,87,89,0.8)")
	c.StrokeRect(bx, by-m.FontBoundingBoxAscent, m.Width, m.FontBoundingBoxAscent+m.FontBoundingBoxDescent)
	g, _ := c.CreateLinearGradient(bx, 0, bx+m.Width, 0)
	g.AddColorStop(0, "#4e79a7")
	g.AddColorStop(1, "#b07aa1")
	c.SetFillStyleGradient(g)
	c.FillText(word, bx, by)
	c.SetFont("11px monospace")
	c.SetFillStyleString("#556")
	c.FillText(fmt.Sprintf("w=%.1f asc=%.1f desc=%.1f", m.Width, m.ActualBoundingBoxAscent, m.ActualBoundingBoxDescent), 20, 225)
	// stroke text, letter spacing, maxWidth, rtl
	c.SetFont("bold 30px sans-serif")
	c.SetStrokeStyleString("#59a14f")
	c.SetLineWidth(1.5)
	c.StrokeText("Outline", 200, 165)
	c.SetFont("14px sans-serif")
	c.SetFillStyleString("#223")
	c.SetLetterSpacing("4px")
	c.FillText("letter spacing", 200, 192)
	c.SetLetterSpacing("0px")
	c.FillText("this long sentence is squeezed by maxWidth", 200, 212, 180)
	c.SetDirection("rtl")
	c.SetTextAlign("start")
	c.FillText("rtl: שלום עולם", 385, 238)
}

func compositing(c *canvas.Context2D) {
	ops := []string{"source-over", "source-in", "source-out", "source-atop", "destination-over", "destination-in",
		"destination-out", "destination-atop", "lighter", "xor", "multiply", "screen", "overlay", "difference", "hue"}
	for i, op := range ops {
		x, y := 10+float64(i%5)*77, 6+float64(i/5)*80
		// draw each sample in an offscreen canvas so unbounded ops stay local
		o := canvas.NewContext2D(70, 60, nil, canvas.DefaultOptions())
		o.SetFillStyleString("#4e79a7")
		o.FillRect(5, 5, 35, 35)
		o.SetGlobalCompositeOperation(op)
		o.SetFillStyleString("rgba(225,87,89,0.85)")
		o.BeginPath()
		o.Arc(42, 32, 20, 0, 2*math.Pi, false)
		o.Fill(canvas.NonZero)
		c.DrawImageAt(o.Bitmap(), x, y)
		c.SetFillStyleString("#556")
		c.SetFont("8.5px sans-serif")
		c.FillText(op, x+2, y+70, 72)
	}
}

func shadows(c *canvas.Context2D) {
	c.SetShadowColor("rgba(0,0,0,0.5)")
	c.SetShadowBlur(12)
	c.SetShadowOffsetX(6)
	c.SetShadowOffsetY(6)
	c.SetFillStyleString("#76b7b2")
	c.BeginPath()
	c.RoundRect(25, 20, 150, 90, canvas.R(20))
	c.Fill(canvas.NonZero)
	c.SetShadowColor("rgba(225,87,89,0.9)")
	c.SetShadowBlur(20)
	c.SetShadowOffsetX(0)
	c.SetShadowOffsetY(0)
	c.SetFillStyleString("#fff")
	c.BeginPath()
	c.RoundRect(210, 20, 160, 90, canvas.Radius{X: 40, Y: 15}, canvas.R(0), canvas.R(30))
	c.Fill(canvas.NonZero)
	c.SetShadowColor("rgba(78,121,167,0.8)")
	c.SetShadowBlur(4)
	c.SetShadowOffsetX(3)
	c.SetShadowOffsetY(3)
	c.SetFont("bold 32px sans-serif")
	c.SetFillStyleString("#4e79a7")
	c.FillText("Shadowed", 30, 170)
	c.SetShadowColor("rgba(0,0,0,0.6)")
	c.SetShadowBlur(8)
	c.SetStrokeStyleString("#edc948")
	c.SetLineWidth(8)
	c.SetLineCap("round")
	c.BeginPath()
	c.MoveTo(220, 200)
	c.BezierCurveTo(260, 120, 320, 260, 370, 160)
	c.Stroke()
	c.SetShadowColor("transparent")
	c.SetFont("12px sans-serif")
	c.SetFillStyleString("#556")
	c.FillText("elliptical & per-corner radii", 210, 130)
}

func patterns(c *canvas.Context2D) {
	tile := canvas.NewContext2D(20, 20, nil, canvas.DefaultOptions())
	tile.SetFillStyleString("#f28e2b")
	tile.FillRect(0, 0, 20, 20)
	tile.SetFillStyleString("#fff")
	tile.BeginPath()
	tile.Arc(10, 10, 5, 0, 2*math.Pi, false)
	tile.Fill(canvas.NonZero)
	p, _ := c.CreatePattern(tile.Bitmap(), "repeat")
	c.SetFillStylePattern(p)
	c.FillRect(15, 10, 170, 110)

	stripes := canvas.NewContext2D(16, 16, nil, canvas.DefaultOptions())
	stripes.SetFillStyleString("#4e79a7")
	stripes.FillRect(0, 0, 8, 16)
	p2, _ := c.CreatePattern(stripes.Bitmap(), "repeat")
	p2.SetTransform(geom.Rotate(math.Pi / 4))
	c.Save()
	c.BeginPath()
	c.Arc(290, 65, 55, 0, 2*math.Pi, false)
	c.Clip(canvas.NonZero)
	c.SetFillStylePattern(p2)
	c.FillRect(230, 5, 120, 120)
	c.Restore()

	// star clip with a radial gradient
	c.Save()
	c.BeginPath()
	for i := 0; i < 10; i++ {
		r := 60.0
		if i%2 == 1 {
			r = 25
		}
		a := float64(i)*math.Pi/5 - math.Pi/2
		c.LineTo(100+r*math.Cos(a), 190+r*math.Sin(a))
	}
	c.ClosePath()
	c.Clip(canvas.NonZero)
	g, _ := c.CreateRadialGradient(90, 175, 5, 100, 190, 70)
	g.AddColorStop(0, "#fff7b0")
	g.AddColorStop(0.5, "#edc948")
	g.AddColorStop(1, "#e15759")
	c.SetFillStyleGradient(g)
	c.FillRect(30, 120, 140, 140)
	c.Restore()
	// evenodd
	c.BeginPath()
	c.Arc(290, 190, 55, 0, 2*math.Pi, false)
	c.Arc(290, 190, 30, 0, 2*math.Pi, false)
	c.SetFillStyleString("#59a14f")
	c.Fill(canvas.EvenOdd)
	c.SetFillStyleString("#556")
	c.FillText("evenodd", 268, 255)
}

func imageData(c *canvas.Context2D) {
	// source image: a colorful gradient scene
	src := canvas.NewContext2D(110, 110, nil, canvas.DefaultOptions())
	g, _ := src.CreateLinearGradient(0, 0, 110, 110)
	g.AddColorStop(0, "#e15759")
	g.AddColorStop(0.5, "#edc948")
	g.AddColorStop(1, "#4e79a7")
	src.SetFillStyleGradient(g)
	src.FillRect(0, 0, 110, 110)
	src.SetFillStyleString("#fff")
	src.SetFont("bold 40px serif")
	src.FillText("Aa", 18, 70)
	src.SetStrokeStyleString("#223")
	src.SetLineWidth(4)
	src.BeginPath()
	src.Arc(55, 55, 45, 0, 2*math.Pi, false)
	src.Stroke()

	id, _ := src.GetImageData(0, 0, 110, 110)
	// putImageData ignores the transform, so effects go through an offscreen canvas.
	put := func(dx, dy float64, f func(d []uint8, i int)) {
		cp := &canvas.ImageData{Width: id.Width, Height: id.Height, Data: append([]uint8(nil), id.Data...)}
		for i := 0; i < len(cp.Data); i += 4 {
			f(cp.Data, i)
		}
		tmp := canvas.NewContext2D(id.Width, id.Height, nil, canvas.DefaultOptions())
		tmp.PutImageData(cp, 0, 0)
		c.DrawImageAt(tmp.Bitmap(), dx, dy)
	}
	put(15, 5, func(d []uint8, i int) {})
	put(140, 5, func(d []uint8, i int) { // grayscale
		v := uint8(0.299*float64(d[i]) + 0.587*float64(d[i+1]) + 0.114*float64(d[i+2]))
		d[i], d[i+1], d[i+2] = v, v, v
	})
	put(265, 5, func(d []uint8, i int) { d[i], d[i+1], d[i+2] = 255-d[i], 255-d[i+1], 255-d[i+2] })
	// posterize + alpha ramp
	put(15, 125, func(d []uint8, i int) {
		for k := 0; k < 3; k++ {
			d[i+k] = d[i+k] / 64 * 85
		}
	})
	put(140, 125, func(d []uint8, i int) {
		x := (i / 4) % 110
		d[i+3] = uint8(x * 255 / 109)
	})
	// pixelate via smoothing-disabled scaling
	small := canvas.NewContext2D(11, 11, nil, canvas.DefaultOptions())
	small.DrawImageScaled(src.Bitmap(), 0, 0, 11, 11)
	c.SetImageSmoothingEnabled(false)
	c.DrawImageScaled(small.Bitmap(), 265, 125, 110, 110)
	c.SetImageSmoothingEnabled(true)
	c.SetFillStyleString("#556")
	c.SetFont("10px sans-serif")
	for i, s := range []string{"original", "grayscale", "invert", "posterize", "alpha ramp", "pixelate"} {
		c.FillText(s, 15+float64(i%3)*125, 120+float64(i/3)*120)
	}
}

func transforms(c *canvas.Context2D) {
	c.Save()
	c.Translate(90, 110)
	for i := 0; i < 12; i++ {
		c.Save()
		c.Rotate(float64(i) * math.Pi / 6)
		c.Translate(45, 0)
		c.Scale(1, 0.5)
		c.SetFillStyleString(fmt.Sprintf("hsl(%d, 70%%, 55%%)", i*30))
		c.BeginPath()
		c.Arc(0, 0, 22, 0, 2*math.Pi, false)
		c.Fill(canvas.NonZero)
		c.Restore()
	}
	c.Restore()
	// Path2D from SVG data, reused with transforms
	heart := canvas.ParsePath2D("M 0 -8 C -4 -18 -22 -14 -18 0 C -15 9 -4 14 0 20 C 4 14 15 9 18 0 C 22 -14 4 -18 0 -8 Z")
	for i := 0; i < 3; i++ {
		c.Save()
		c.Translate(230+float64(i)*55, 50)
		s := 0.8 + 0.4*float64(i)
		c.Scale(s, s)
		c.SetFillStyleString(palette[2+i])
		c.FillPath(heart, canvas.NonZero)
		c.Restore()
	}
	// filters
	draw := func(x float64, f string) {
		c.Save()
		c.SetFilter(f)
		c.SetFillStyleString("#4e79a7")
		c.FillRect(x, 120, 40, 40)
		c.SetFillStyleString("#e15759")
		c.BeginPath()
		c.Arc(x+35, 155, 18, 0, 2*math.Pi, false)
		c.Fill(canvas.NonZero)
		c.Restore()
		c.SetFillStyleString("#556")
		c.SetFont("9px sans-serif")
		c.FillText(f, x-4, 195)
	}
	draw(195, "blur(3px)")
	draw(260, "grayscale(1)")
	draw(325, "drop-shadow(4px 4px 3px #333)")
	c.Save()
	c.SetFilter("hue-rotate(120deg) saturate(2)")
	c.SetFillStyleString("#e15759")
	c.FillRect(260, 205, 40, 30)
	c.Restore()
	c.Save()
	c.SetFilter("sepia(1) contrast(150%)")
	c.SetFillStyleString("#4e79a7")
	c.FillRect(325, 205, 40, 30)
	c.Restore()
	c.SetFillStyleString("#556")
	c.FillText("skew + setTransform", 20, 245)
	c.Save()
	c.Transform(1, 0, -0.4, 1, 0, 0)
	c.SetFillStyleString("rgba(89,161,79,0.6)")
	c.FillRect(150, 205, 60, 30)
	c.Restore()
}
