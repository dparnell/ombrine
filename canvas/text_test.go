package canvas

import (
	"math"
	"testing"
)

func TestTextAttributes(t *testing.T) {
	c := newCtx(10, 10)
	for _, v := range []string{"start", "end", "left", "right", "center"} {
		c.SetTextAlign(v)
		if c.TextAlign() != v {
			t.Error(v)
		}
	}
	c.SetTextAlign("LEFT")
	c.SetTextAlign("middle")
	if c.TextAlign() != "center" {
		t.Error("invalid textAlign accepted")
	}
	for _, v := range []string{"top", "hanging", "middle", "alphabetic", "ideographic", "bottom"} {
		c.SetTextBaseline(v)
		if c.TextBaseline() != v {
			t.Error(v)
		}
	}
	c.SetTextBaseline("center")
	if c.TextBaseline() != "bottom" {
		t.Error("invalid baseline accepted")
	}
	for _, v := range []string{"ltr", "rtl", "inherit"} {
		c.SetDirection(v)
		if c.Direction() != v {
			t.Error(v)
		}
	}
	c.SetDirection("RTL")
	if c.Direction() != "inherit" {
		t.Error("invalid direction accepted")
	}
}

func TestMeasureText(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFont("50px sans-serif")
	m := c.MeasureText("Hello")
	if !(m.Width > 50 && m.Width < 250) {
		t.Fatalf("width %v", m.Width)
	}
	if m2 := c.MeasureText("HelloHello"); !near2(m2.Width, 2*m.Width, 0.5) {
		t.Errorf("width not additive: %v vs %v", m2.Width, m.Width)
	}
	if c.MeasureText("").Width != 0 {
		t.Error("empty width")
	}
	// whitespace normalization: tabs/newlines become spaces
	if a, b := c.MeasureText("a\tb").Width, c.MeasureText("a b").Width; !near2(a, b, 1e-9) {
		t.Errorf("tab %v vs space %v", a, b)
	}
	// alphabetic baseline metrics
	if !near2(m.AlphabeticBaseline, 0, 1e-9) {
		t.Errorf("alphabeticBaseline %v", m.AlphabeticBaseline)
	}
	if !(m.HangingBaseline > 0 && m.IdeographicBaseline < 0) {
		t.Errorf("baselines %v %v", m.HangingBaseline, m.IdeographicBaseline)
	}
	if !near2(m.EmHeightAscent+m.EmHeightDescent, 50, 1e-9) {
		t.Errorf("em height %v + %v", m.EmHeightAscent, m.EmHeightDescent)
	}
	if !(m.FontBoundingBoxAscent > 30 && m.FontBoundingBoxDescent > 5) {
		t.Errorf("font bbox %v %v", m.FontBoundingBoxAscent, m.FontBoundingBoxDescent)
	}
	// "H" ink: cap height above the baseline, nothing below
	h := c.MeasureText("H")
	if !(h.ActualBoundingBoxAscent > 25 && h.ActualBoundingBoxAscent < 50) || math.Abs(h.ActualBoundingBoxDescent) > 1 {
		t.Errorf("H ink %v %v", h.ActualBoundingBoxAscent, h.ActualBoundingBoxDescent)
	}
	g := c.MeasureText("g")
	if !(g.ActualBoundingBoxDescent > 5) {
		t.Errorf("g descent %v", g.ActualBoundingBoxDescent)
	}
	// textBaseline shifts metrics: top → em ascent 0
	c.SetTextBaseline("top")
	top := c.MeasureText("H")
	if !near2(top.EmHeightAscent, 0, 1e-9) || !near2(top.AlphabeticBaseline, -m.EmHeightAscent, 1e-9) {
		t.Errorf("top baseline: %+v", top)
	}
	c.SetTextBaseline("bottom")
	bot := c.MeasureText("H")
	if !near2(bot.EmHeightDescent, 0, 1e-9) {
		t.Errorf("bottom baseline: %+v", bot)
	}
	c.SetTextBaseline("middle")
	mid := c.MeasureText("H")
	if !near2(mid.EmHeightAscent, mid.EmHeightDescent, 1e-9) {
		t.Errorf("middle baseline %+v", mid)
	}
	c.SetTextBaseline("hanging")
	if hb := c.MeasureText("H"); !near2(hb.HangingBaseline, 0, 1e-9) {
		t.Errorf("hanging %v", hb.HangingBaseline)
	}
	c.SetTextBaseline("ideographic")
	if ib := c.MeasureText("H"); !near2(ib.IdeographicBaseline, 0, 1e-9) {
		t.Errorf("ideographic %v", ib.IdeographicBaseline)
	}
	c.SetTextBaseline("alphabetic")

	// textAlign shifts actualBoundingBoxLeft/Right
	c.SetTextAlign("left")
	l := c.MeasureText("Hello")
	c.SetTextAlign("right")
	r := c.MeasureText("Hello")
	if !near2(r.ActualBoundingBoxLeft-l.ActualBoundingBoxLeft, l.Width, 1e-6) || !near2(l.ActualBoundingBoxRight-r.ActualBoundingBoxRight, l.Width, 1e-6) {
		t.Errorf("align: left %+v right %+v", l, r)
	}
	c.SetTextAlign("center")
	ce := c.MeasureText("Hello")
	if !near2(ce.ActualBoundingBoxRight, l.ActualBoundingBoxRight-l.Width/2, 1e-6) {
		t.Errorf("center %+v", ce)
	}
	// start/end follow direction
	c.SetTextAlign("end")
	c.SetDirection("ltr")
	e := c.MeasureText("Hello")
	if !near2(e.ActualBoundingBoxRight, r.ActualBoundingBoxRight, 1e-6) {
		t.Error("end ltr == right")
	}
	c.SetDirection("rtl")
	e = c.MeasureText("Hello")
	if !near2(e.ActualBoundingBoxRight, l.ActualBoundingBoxRight, 1e-6) {
		t.Error("end rtl == left")
	}
	c.SetDirection("inherit")
	c.SetElementStyle(ElementStyle{Color: rgb(0, 0, 0), RTL: true})
	c.SetTextAlign("start")
	e = c.MeasureText("Hello")
	if !near2(e.ActualBoundingBoxRight, r.ActualBoundingBoxRight, 1e-6) {
		t.Error("start inherit rtl == right")
	}

	// font size scales metrics
	c = newCtx(10, 10)
	c.SetFont("10px sans-serif")
	a := c.MeasureText("abc").Width
	c.SetFont("20px sans-serif")
	if b := c.MeasureText("abc").Width; !near2(b, 2*a, 0.01) {
		t.Errorf("scaling %v %v", a, b)
	}
	// fontKerning none doesn't crash; small text measure
	c.SetFontKerning("none")
	c.MeasureText("AVAVA")
	c.SetFont("0px serif")
	if w := c.MeasureText("abc").Width; w != 0 {
		t.Errorf("0px width %v", w)
	}
}

func inkCount(c *Context2D, x0, y0, x1, y1 int) int {
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if px(c, x, y)[3] > 0 {
				n++
			}
		}
	}
	return n
}

func TestFillText(t *testing.T) {
	c := newCtx(200, 60)
	c.SetFont("40px sans-serif")
	c.SetFillStyleString("#0f0")
	c.FillText("HHH", 10, 45)
	if inkCount(c, 0, 0, 200, 60) < 200 {
		t.Fatal("no text drawn")
	}
	// nothing above the cap height or below baseline for "H"
	if inkCount(c, 0, 0, 200, 10) != 0 || inkCount(c, 0, 47, 200, 60) != 0 {
		t.Error("ink outside the expected box")
	}
	// textBaseline top: text hangs below y
	c = newCtx(200, 60)
	c.SetFont("40px sans-serif")
	c.SetTextBaseline("top")
	c.FillText("HHH", 10, 5)
	if inkCount(c, 0, 0, 200, 5) != 0 || inkCount(c, 0, 5, 200, 50) == 0 {
		t.Error("top baseline")
	}
	// textAlign right: ink to the left of x
	c = newCtx(200, 60)
	c.SetFont("40px sans-serif")
	c.SetTextAlign("right")
	c.FillText("HHH", 100, 45)
	if inkCount(c, 101, 0, 200, 60) != 0 || inkCount(c, 0, 0, 100, 60) == 0 {
		t.Error("right align")
	}
	// maxWidth compresses
	c = newCtx(200, 60)
	c.SetFont("40px sans-serif")
	c.FillText("HHHHHHHH", 0, 45, 50)
	if inkCount(c, 52, 0, 200, 60) != 0 || inkCount(c, 0, 0, 50, 60) == 0 {
		t.Error("maxWidth")
	}
	// non-positive, NaN or infinite maxWidth / coordinates draw nothing
	c = newCtx(200, 60)
	c.FillText("HHH", 10, 45, 0)
	c.FillText("HHH", 10, 45, -1)
	c.FillText("HHH", 10, 45, math.NaN())
	c.FillText("HHH", 10, 45, math.Inf(1))
	c.FillText("HHH", math.NaN(), 45)
	c.FillText("HHH", 10, math.Inf(1))
	if inkCount(c, 0, 0, 200, 60) != 0 {
		t.Error("non-finite drew")
	}
	// strokeText draws outlines
	c = newCtx(200, 60)
	c.SetFont("40px sans-serif")
	c.SetStrokeStyleString("#00f")
	c.StrokeText("O", 10, 45)
	if inkCount(c, 0, 0, 200, 60) == 0 {
		t.Error("strokeText")
	}
	// transform applies; gradient follows the CTM
	c = newCtx(200, 60)
	c.SetFont("40px sans-serif")
	g, _ := c.CreateLinearGradient(0, 0, 200, 0)
	g.AddColorStop(0, "#0f0")
	g.AddColorStop(1, "#0f0")
	c.SetFillStyleGradient(g)
	c.Translate(100, 0)
	c.Rotate(0.1)
	c.FillText("HHH", 0, 45, 50)
	if inkCount(c, 100, 0, 200, 60) == 0 {
		t.Error("transformed text")
	}
	// rtl text renders
	c = newCtx(200, 60)
	c.SetDirection("rtl")
	c.FillText("abc שלום", 190, 45)
	if inkCount(c, 0, 0, 200, 60) == 0 {
		t.Error("rtl text")
	}
	// huge strings are bounded
	big := make([]byte, maxTextLength*2)
	for i := range big {
		big[i] = 'x'
	}
	c.MeasureText(string(big))
}
