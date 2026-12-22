package canvas

import "testing"

// 2d.fillStyle.parse.* and friends.
func TestFillStyleParse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"#0f0", "#00ff00"},
		{"#00FF00", "#00ff00"},
		{"#0f08", "rgba(0, 255, 0, 0.533)"},
		{"rgb(0, 255, 0)", "#00ff00"},
		{"rgb(0%, 100%, 0%)", "#00ff00"},
		{"rgba(0, 255, 0, 1.0)", "#00ff00"},
		{"rgba(0, 255, 0, 0.5)", "rgba(0, 255, 0, 0.5)"},
		{"rgba(0, 255, 0, 0)", "rgba(0, 255, 0, 0)"},
		{"transparent", "rgba(0, 0, 0, 0)"},
		{"lime", "#00ff00"},
		{"LiMe", "#00ff00"},
		{"hsl(120, 100%, 50%)", "#00ff00"},
		{"hsla(120, 100%, 50%, 0.25)", "rgba(0, 255, 0, 0.25)"},
		{"rgb(0 255 0 / 50%)", "rgba(0, 255, 0, 0.5)"},
		{"  #0f0  ", "#00ff00"},
		{"rgb(-100, 300, 0)", "#00ff00"},
		{"currentColor", "#000000"},
	}
	for _, tc := range cases {
		c := newCtx(10, 10)
		c.SetFillStyleString("#f00")
		c.SetFillStyleString(tc.in)
		if got := c.FillStyle(); got != tc.want {
			t.Errorf("fillStyle = %q → %v, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFillStyleInvalid(t *testing.T) {
	for _, in := range []string{"", "#0f", "#00f0f", "#ff00000", "rgb(0, 255)", "rgb(0, 255, 0", "garbage", "red blue",
		"rgb(0, 255, 0) x", "inherit", "#g00", "rgb(0,255,0);", "url(x)", "hsl(120, 100%, 50%, 1, 1)"} {
		c := newCtx(10, 10)
		c.SetFillStyleString("#0f0")
		c.SetFillStyleString(in)
		if got := c.FillStyle(); got != "#00ff00" {
			t.Errorf("fillStyle = %q changed value to %v", in, got)
		}
	}
}

func TestCurrentColorElement(t *testing.T) {
	c := newCtx(10, 10)
	c.SetElementStyle(ElementStyle{Color: rgb(0, 255, 0)})
	c.SetFillStyleString("currentcolor")
	if got := c.FillStyle(); got != "#00ff00" {
		t.Fatalf("got %v", got)
	}
	c.FillRect(0, 0, 10, 10)
	assertGreen(t, c, [2]int{5, 5})
}

func TestStyleDefaults(t *testing.T) {
	c := newCtx(10, 10)
	checks := []struct {
		name      string
		got, want any
	}{
		{"fillStyle", c.FillStyle(), "#000000"},
		{"strokeStyle", c.StrokeStyle(), "#000000"},
		{"shadowColor", c.ShadowColor(), "rgba(0, 0, 0, 0)"},
		{"globalAlpha", c.GlobalAlpha(), 1.0},
		{"globalCompositeOperation", c.GlobalCompositeOperation(), "source-over"},
		{"lineWidth", c.LineWidth(), 1.0},
		{"lineCap", c.LineCap(), "butt"},
		{"lineJoin", c.LineJoin(), "miter"},
		{"miterLimit", c.MiterLimit(), 10.0},
		{"lineDashOffset", c.LineDashOffset(), 0.0},
		{"font", c.Font(), "10px sans-serif"},
		{"textAlign", c.TextAlign(), "start"},
		{"textBaseline", c.TextBaseline(), "alphabetic"},
		{"direction", c.Direction(), "inherit"},
		{"letterSpacing", c.LetterSpacing(), "0px"},
		{"wordSpacing", c.WordSpacing(), "0px"},
		{"fontKerning", c.FontKerning(), "auto"},
		{"fontStretch", c.FontStretch(), "normal"},
		{"fontVariantCaps", c.FontVariantCaps(), "normal"},
		{"textRendering", c.TextRendering(), "auto"},
		{"imageSmoothingEnabled", c.ImageSmoothingEnabled(), true},
		{"imageSmoothingQuality", c.ImageSmoothingQuality(), "low"},
		{"filter", c.Filter(), "none"},
		{"shadowBlur", c.ShadowBlur(), 0.0},
	}
	for _, ch := range checks {
		if ch.got != ch.want {
			t.Errorf("%s = %v, want %v", ch.name, ch.got, ch.want)
		}
	}
	if len(c.GetLineDash()) != 0 {
		t.Errorf("lineDash not empty")
	}
}
