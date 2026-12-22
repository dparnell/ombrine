package canvas

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"math"
	"strings"
	"testing"

	"browser/internal/geom"
)

// 2d.shadow.*
func TestShadowAttributes(t *testing.T) {
	c := newCtx(10, 10)
	c.SetShadowBlur(-1)
	c.SetShadowBlur(math.NaN())
	c.SetShadowBlur(math.Inf(1))
	if c.ShadowBlur() != 0 {
		t.Error(c.ShadowBlur())
	}
	c.SetShadowBlur(5)
	c.SetShadowOffsetX(math.Inf(-1))
	c.SetShadowOffsetY(math.NaN())
	c.SetShadowOffsetX(-3)
	if c.ShadowBlur() != 5 || c.ShadowOffsetX() != -3 || c.ShadowOffsetY() != 0 {
		t.Error("attrs")
	}
	c.SetShadowColor("lime")
	c.SetShadowColor("bogus")
	if c.ShadowColor() != "#00ff00" {
		t.Error(c.ShadowColor())
	}
	c.SetShadowColor("rgba(0, 0, 0, 0.5)")
	if c.ShadowColor() != "rgba(0, 0, 0, 0.5)" {
		t.Error(c.ShadowColor())
	}
}

func TestShadowRender(t *testing.T) {
	// 2d.shadow.offset.positiveX
	c := newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.SetShadowColor("#0f0")
	c.SetShadowOffsetX(50)
	c.FillRect(0, 0, 50, 50)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})

	// shadows ignore the CTM (offset in device px)
	c = newCtx(100, 50)
	red(c)
	c.SetFillStyleString("#0f0")
	c.SetShadowColor("#0f0")
	c.SetShadowOffsetX(50)
	c.Scale(0.5, 1)
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})

	// transparent shadow color: no shadow (2d.shadow.attributes.shadowColor.initial)
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.SetShadowOffsetX(50)
	c.FillRect(0, 0, 50, 50)
	assertPixel(t, c, 75, 25, 0, 0, 0, 0, 0)

	// alpha: shadow uses globalAlpha too
	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.SetShadowColor("#00f")
	c.SetShadowOffsetY(50)
	c.SetGlobalAlpha(0.5)
	c.FillRect(0, -50, 100, 50)
	assertPixel(t, c, 50, 25, 0, 0, 255, 127, 3)

	// blur spreads
	c = newCtx(100, 50)
	c.SetShadowColor("#00f")
	c.SetShadowBlur(10)
	c.SetFillStyleString("#00f")
	c.FillRect(40, 15, 20, 20)
	p := px(c, 37, 25)
	if p[3] == 0 || p[3] == 255 {
		t.Errorf("blur edge alpha %v", p)
	}

	// shadow for strokes and text
	c = newCtx(100, 50)
	red(c)
	c.SetStrokeStyleString("#f00")
	c.SetShadowColor("#0f0")
	c.SetShadowOffsetY(50)
	c.SetLineWidth(50)
	c.BeginPath()
	c.MoveTo(0, -25)
	c.LineTo(100, -25)
	c.Stroke()
	assertGreen(t, c, [2]int{50, 25})
}

// 2d.line.*
func TestLineAttributes(t *testing.T) {
	c := newCtx(10, 10)
	c.SetLineWidth(1.5)
	for _, v := range []float64{0, -1, math.Inf(1), math.Inf(-1), math.NaN()} {
		c.SetLineWidth(v)
	}
	if c.LineWidth() != 1.5 {
		t.Error(c.LineWidth())
	}
	c.SetMiterLimit(1.5)
	for _, v := range []float64{0, -1, math.Inf(1), math.NaN()} {
		c.SetMiterLimit(v)
	}
	if c.MiterLimit() != 1.5 {
		t.Error(c.MiterLimit())
	}
	c.SetLineCap("round")
	c.SetLineCap("bevel")
	c.SetLineCap("Round")
	if c.LineCap() != "round" {
		t.Error(c.LineCap())
	}
	c.SetLineJoin("bevel")
	c.SetLineJoin("butt")
	if c.LineJoin() != "bevel" {
		t.Error(c.LineJoin())
	}
	// lineDash
	c.SetLineDash([]float64{1, 2, 3})
	if d := c.GetLineDash(); len(d) != 6 || d[3] != 1 || d[5] != 3 {
		t.Errorf("odd dash not duplicated: %v", d)
	}
	c.SetLineDash([]float64{4, -1})
	c.SetLineDash([]float64{4, math.NaN()})
	c.SetLineDash([]float64{math.Inf(1), 2})
	if d := c.GetLineDash(); len(d) != 6 {
		t.Errorf("invalid dash accepted: %v", d)
	}
	d := c.GetLineDash()
	d[0] = 99
	if c.GetLineDash()[0] == 99 {
		t.Error("getLineDash returns internal storage")
	}
	c.SetLineDash(make([]float64, maxDashCount+1))
	if len(c.GetLineDash()) != 6 {
		t.Error("huge dash list accepted")
	}
	c.SetLineDash(nil)
	if len(c.GetLineDash()) != 0 {
		t.Error("reset dash")
	}
	c.SetLineDashOffset(3)
	c.SetLineDashOffset(math.NaN())
	if c.LineDashOffset() != 3 {
		t.Error(c.LineDashOffset())
	}
}

func TestLineRender(t *testing.T) {
	// 2d.line.cap.butt / square
	c := newCtx(100, 50)
	c.SetLineWidth(20)
	c.SetStrokeStyleString("#0f0")
	c.SetLineCap("square")
	c.BeginPath()
	c.MoveTo(25, 25)
	c.LineTo(75, 25)
	c.Stroke()
	assertGreen(t, c, [2]int{17, 25}, [2]int{83, 25})
	assertPixel(t, c, 13, 25, 0, 0, 0, 0, 0)

	// 2d.line.join.round vs miter: corner pixel
	for _, tc := range []struct {
		join  string
		inked bool
	}{{"miter", true}, {"bevel", false}, {"round", false}} {
		c = newCtx(100, 50)
		c.SetLineWidth(20)
		c.SetLineJoin(tc.join)
		c.SetStrokeStyleString("#0f0")
		c.BeginPath()
		c.MoveTo(20, 40)
		c.LineTo(20, 20)
		c.LineTo(80, 20)
		c.Stroke()
		p := px(c, 11, 11)
		if (p[3] > 128) != tc.inked {
			t.Errorf("join %s corner %v", tc.join, p)
		}
	}

	// miter limit: sharp angle falls back to bevel
	c = newCtx(100, 50)
	c.SetLineWidth(10)
	c.SetMiterLimit(1)
	c.SetStrokeStyleString("#0f0")
	c.BeginPath()
	c.MoveTo(20, 40)
	c.LineTo(20, 20)
	c.LineTo(80, 20)
	c.Stroke()
	assertPixel(t, c, 16, 16, 0, 0, 0, 0, 2)

	// dashes: 2d.line.lineDash
	c = newCtx(100, 50)
	c.SetLineWidth(10)
	c.SetStrokeStyleString("#0f0")
	c.SetLineDash([]float64{10, 10})
	c.BeginPath()
	c.MoveTo(0, 25)
	c.LineTo(100, 25)
	c.Stroke()
	assertGreen(t, c, [2]int{5, 25}, [2]int{25, 25})
	assertPixel(t, c, 15, 25, 0, 0, 0, 0, 0)
	// offset shifts
	c = newCtx(100, 50)
	c.SetLineWidth(10)
	c.SetStrokeStyleString("#0f0")
	c.SetLineDash([]float64{10, 10})
	c.SetLineDashOffset(10)
	c.BeginPath()
	c.MoveTo(0, 25)
	c.LineTo(100, 25)
	c.Stroke()
	assertPixel(t, c, 5, 25, 0, 0, 0, 0, 0)
	assertGreen(t, c, [2]int{15, 25})

	// pathological dashes do not hang
	c = newCtx(100, 50)
	c.SetLineDash([]float64{1e-9, 1e-9})
	c.BeginPath()
	c.MoveTo(-1e7, 25)
	c.LineTo(1e7, 25)
	c.Stroke()
}

// 2d.state.*
func TestStateStack(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.SetLineWidth(3)
	c.SetLineDash([]float64{1, 2})
	c.SetFont("20px serif")
	c.SetTextAlign("center")
	c.SetGlobalCompositeOperation("xor")
	c.SetShadowBlur(3)
	c.SetFilter("blur(2px)")
	c.SetImageSmoothingEnabled(false)
	c.Translate(5, 5)
	c.Save()
	c.SetFillStyleString("#f00")
	c.SetLineWidth(7)
	c.SetLineDash([]float64{5})
	c.SetFont("30px monospace")
	c.SetTextAlign("left")
	c.SetGlobalCompositeOperation("copy")
	c.SetShadowBlur(9)
	c.SetFilter("none")
	c.SetImageSmoothingEnabled(true)
	c.Translate(10, 10)
	c.Restore()
	if c.FillStyle() != "#00ff00" || c.LineWidth() != 3 || len(c.GetLineDash()) != 2 || c.Font() != "20px serif" ||
		c.TextAlign() != "center" || c.GlobalCompositeOperation() != "xor" || c.ShadowBlur() != 3 ||
		c.Filter() != "blur(2px)" || c.ImageSmoothingEnabled() || c.GetTransform() != geom.Translate(5, 5) {
		t.Error("state not restored")
	}
	// restore on an empty stack is a no-op
	c.Restore()
	c.Restore()
	if c.FillStyle() != "#00ff00" {
		t.Error("underflow")
	}
	// path is not part of the state
	c = newCtx(100, 50)
	red(c)
	c.Save()
	c.Rect(0, 0, 100, 50)
	c.Restore()
	c.SetFillStyleString("#0f0")
	c.Fill(NonZero)
	assertGreen(t, c, [2]int{50, 25})
	// clip is part of the state
	c = newCtx(100, 50)
	red(c)
	c.Save()
	c.Rect(0, 0, 1, 1)
	c.Clip(NonZero)
	c.Restore()
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})
	// deep nesting stays balanced
	c = newCtx(10, 10)
	for i := 0; i < maxSaveDepth+100; i++ {
		c.Save()
		c.SetLineWidth(float64(i + 2))
	}
	for i := 0; i < maxSaveDepth+100; i++ {
		c.Restore()
	}
	if c.LineWidth() != 1 {
		t.Errorf("deep save/restore: %v", c.LineWidth())
	}
}

// reset() and canvas resizing.
func TestReset(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	c.Translate(10, 10)
	c.Save()
	c.Rect(0, 0, 10, 10)
	c.SetLineWidth(5)
	c.Reset()
	assertPixel(t, c, 50, 25, 0, 0, 0, 0, 0)
	if c.GetTransform() != geom.Identity || c.LineWidth() != 1 || c.FillStyle() != "#000000" {
		t.Error("state not reset")
	}
	c.SetFillStyleString("#0f0")
	c.Fill(NonZero) // path is empty
	assertPixel(t, c, 5, 5, 0, 0, 0, 0, 0)
	c.Restore() // stack is empty
	if c.LineWidth() != 1 {
		t.Error("stack not cleared")
	}
	c.Resize(20, 30)
	if c.Width() != 20 || c.Height() != 30 || c.Bitmap().Rect.Dx() != 20 {
		t.Error("resize")
	}
}

func TestAlphaFalse(t *testing.T) {
	o := DefaultOptions()
	o.Alpha = false
	c := NewContext2D(100, 50, fonts(), o)
	assertPixel(t, c, 50, 25, 0, 0, 0, 255, 0)
	if c.ContextAttributes().Alpha {
		t.Error("attributes")
	}
	c.SetFillStyleString("rgba(0, 255, 0, 0.5)")
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 128, 0, 255, 1)
	c.ClearRect(0, 0, 50, 50)
	assertPixel(t, c, 25, 25, 0, 0, 0, 255, 0)
	c.SetGlobalCompositeOperation("copy")
	c.SetFillStyleString("rgba(0, 0, 255, 0.5)")
	c.FillRect(0, 0, 10, 10)
	assertPixel(t, c, 50, 25, 0, 0, 0, 255, 0) // copy cleared outside → opaque black
	assertPixel(t, c, 5, 5, 0, 0, 128, 255, 1)
	id, _ := c.CreateImageData(1, 1)
	c.PutImageData(id, 5, 5)
	assertPixel(t, c, 5, 5, 0, 0, 0, 255, 0)
	c.Reset()
	assertPixel(t, c, 5, 5, 0, 0, 0, 255, 0)
}

func TestLimits(t *testing.T) {
	c := newCtx(MaxDimension+1, 1)
	if c.Width() != MaxDimension+1 || !c.Bitmap().Rect.Empty() {
		t.Fatal("over-limit canvas should be 0×0")
	}
	c.FillRect(0, 0, 10, 10)
	c.FillText("hi", 0, 10)
	c.DrawImageAt(solid(2, 2, rgbaN(0, 255, 0, 255)), 0, 0)
	c.Rect(0, 0, 1, 1)
	c.Fill(NonZero)
	c.Stroke()
	c.Clip(NonZero)
	id, err := c.GetImageData(0, 0, 2, 2)
	if err != nil || id.Data[3] != 0 {
		t.Error("getImageData on 0×0")
	}
	if u, _ := c.DataURL("image/png"); u != "data:," {
		t.Errorf("dataURL %q", u)
	}
	c = newCtx(-5, 10)
	if c.Width() != 0 {
		t.Error("negative size")
	}
	// path point cap
	c = newCtx(10, 10)
	for i := 0; i < maxPathPoints+10; i++ {
		c.LineTo(float64(i%7), float64(i%5))
	}
	if n := len(c.path.Points()); n > maxPathPoints {
		t.Errorf("path grew to %d points", n)
	}
	c.Fill(NonZero)
}

func TestEncode(t *testing.T) {
	c := newCtx(20, 10)
	c.SetFillStyleString("rgba(0, 255, 0, 0.5)")
	c.FillRect(0, 0, 20, 10)
	b := c.ToPNG()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r, g, _, a := img.At(5, 5).RGBA()
	if r != 0 || g>>8 < 125 || g>>8 > 130 || a>>8 < 126 || a>>8 > 129 {
		t.Errorf("png pixel %v %v %v", r, g, a)
	}
	u, err := c.DataURL("image/png")
	if err != nil || !strings.HasPrefix(u, "data:image/png;base64,") {
		t.Fatal(u, err)
	}
	if _, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(u, "data:image/png;base64,")); err != nil {
		t.Error(err)
	}
	u, _ = c.DataURL("image/jpeg", 0.5)
	if !strings.HasPrefix(u, "data:image/jpeg;base64,/9j/") {
		t.Errorf("jpeg %q", u[:30])
	}
	u, _ = c.DataURL("image/webp")
	if !strings.HasPrefix(u, "data:image/png;") {
		t.Error("unsupported type should fall back to png")
	}
	u, _ = c.DataURL("IMAGE/JPEG", math.NaN())
	if !strings.HasPrefix(u, "data:image/jpeg;") {
		t.Error("case-insensitive type")
	}
	c.Taint()
	if _, err := c.DataURL(""); err == nil {
		t.Error("tainted canvas encoded")
	}
	_, err = c.GetImageData(0, 0, 1, 1)
	assertErrName(t, err, "SecurityError")
}

func TestFilter(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFilter("blur(5px) drop-shadow(1px 2px 3px red)")
	if c.Filter() != "blur(5px) drop-shadow(1px 2px 3px red)" {
		t.Error(c.Filter())
	}
	c.SetFilter("bogus(1)")
	c.SetFilter("blur(-1px)")
	c.SetFilter("inherit")
	if c.Filter() != "blur(5px) drop-shadow(1px 2px 3px red)" {
		t.Error("invalid filter accepted:", c.Filter())
	}
	c.SetFilter("none")
	if c.Filter() != "none" {
		t.Error(c.Filter())
	}
	c.SetFilter("url(#x)") // accepted, no effect
	if c.Filter() != "url(#x)" {
		t.Error(c.Filter())
	}
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})

	// grayscale
	c = newCtx(100, 50)
	c.SetFilter("grayscale(100%)")
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	p := px(c, 50, 25)
	if p[0] != p[1] || p[1] != p[2] || p[3] != 255 {
		t.Errorf("grayscale %v", p)
	}
	// invert
	c = newCtx(100, 50)
	c.SetFilter("invert(1)")
	c.SetFillStyleString("#f0f")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{50, 25})
	// opacity
	c = newCtx(100, 50)
	c.SetFilter("opacity(50%)")
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertPixel(t, c, 50, 25, 0, 255, 0, 128, 2)
	// blur spreads beyond the shape
	c = newCtx(100, 50)
	c.SetFilter("blur(4px)")
	c.SetFillStyleString("#0f0")
	c.FillRect(40, 15, 20, 20)
	if p := px(c, 37, 25); p[3] == 0 || p[3] == 255 {
		t.Errorf("blur edge %v", p)
	}
	// drop-shadow
	c = newCtx(100, 50)
	c.SetFilter("drop-shadow(50px 0px 0px #0f0)")
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 50, 50)
	assertGreen(t, c, [2]int{25, 25}, [2]int{75, 25})
	// filter respects clip and composite
	c = newCtx(100, 50)
	red(c)
	c.Rect(0, 0, 50, 50)
	c.Clip(NonZero)
	c.SetFilter("brightness(100%)")
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	assertGreen(t, c, [2]int{25, 25})
	assertPixel(t, c, 75, 25, 255, 0, 0, 255, 0)
	// hue-rotate 180deg turns red into cyan-ish
	c = newCtx(10, 10)
	c.SetFilter("hue-rotate(180deg)")
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 10, 10)
	if p := px(c, 5, 5); p[0] > 60 || p[1] < 60 || p[2] < 60 {
		t.Errorf("hue-rotate %v", p)
	}
}

func TestMiscAttributes(t *testing.T) {
	c := newCtx(10, 10)
	c.SetTransformMatrix(geom.Matrix{A: 2, D: 2, E: 1})
	if c.GetTransform() != (geom.Matrix{A: 2, D: 2, E: 1}) {
		t.Error("setTransform(matrix)")
	}
	c.SetTransformMatrix(geom.Matrix{A: math.NaN(), D: 1})
	if c.GetTransform() != (geom.Matrix{A: 2, D: 2, E: 1}) {
		t.Error("non-finite matrix accepted")
	}
	c.SetImageSmoothingQuality("high")
	c.SetImageSmoothingQuality("best")
	if c.ImageSmoothingQuality() != "high" {
		t.Error(c.ImageSmoothingQuality())
	}
	if c.Lang() != "inherit" {
		t.Error(c.Lang())
	}
	c.SetLang("en-US")
	if c.Lang() != "en-US" {
		t.Error(c.Lang())
	}
	if c.IsContextLost() || !c.OriginClean() {
		t.Error("flags")
	}
	// generic style setters
	g, _ := c.CreateLinearGradient(0, 0, 1, 1)
	c.SetStrokeStyle(g)
	if c.StrokeStyle() != any(g) {
		t.Error("strokeStyle gradient")
	}
	c.SetStrokeStyle(42) // ignored
	c.SetStrokeStyle((*CanvasGradient)(nil))
	if c.StrokeStyle() != any(g) {
		t.Error("invalid strokeStyle value accepted")
	}
	c.SetFillStyle("rgba(1,2,3,0.25)")
	if c.FillStyle() != "rgba(1, 2, 3, 0.25)" {
		t.Error(c.FillStyle())
	}
	if col, ok := ParseColor("hsl(0 100% 50%)"); !ok || col != rgbaN(255, 0, 0, 255) {
		t.Error("ParseColor", col, ok)
	}
}

// 2d.path.stroke.prune.*, 2d.line.cap.closed, 2d.line.width.transformed
func TestStrokeEdgeCases(t *testing.T) {
	c := newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.SetStrokeStyleString("#f00")
	c.SetLineWidth(100)
	c.BeginPath()
	c.MoveTo(50, 25)
	c.LineTo(50, 25)
	c.MoveTo(50, 25)
	c.QuadraticCurveTo(50, 25, 50, 25)
	c.MoveTo(50, 25)
	c.BezierCurveTo(50, 25, 50, 25, 50, 25)
	c.MoveTo(50, 25)
	c.ClosePath()
	c.Rect(50, 25, 0, 0)
	c.Stroke()
	c.StrokeRect(50, 25, 0, 0)
	assertGreen(t, c, [2]int{50, 25})

	// caps are not drawn on closed subpaths
	c = newCtx(100, 50)
	c.SetFillStyleString("#0f0")
	c.FillRect(0, 0, 100, 50)
	c.SetStrokeStyleString("#f00")
	c.SetLineCap("square")
	c.SetLineJoin("bevel")
	c.SetLineWidth(20)
	c.BeginPath()
	c.MoveTo(60, 20)
	c.LineTo(80, 20)
	c.LineTo(80, 30)
	c.LineTo(60, 30)
	c.ClosePath()
	c.Stroke()
	assertGreen(t, c, [2]int{51, 11}, [2]int{88, 39})

	// line width is transformed (non-uniformly)
	c = newCtx(100, 50)
	c.SetFillStyleString("#f00")
	c.FillRect(0, 0, 100, 50)
	c.SetStrokeStyleString("#0f0")
	c.SetLineWidth(4)
	c.Scale(25, 1) // width 4 → 100 horizontally, 4 vertically
	c.BeginPath()
	c.MoveTo(2, -100)
	c.LineTo(2, 200)
	c.Stroke()
	assertGreen(t, c, [2]int{1, 25}, [2]int{50, 25}, [2]int{98, 25})
}
