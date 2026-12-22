package canvas

import "testing"

// 2d.text.font.parse.*
func TestFontParse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"20px serif", "20px serif"},
		{"20PX   SERIF", "20px serif"},
		{"1px sans-serif", "1px sans-serif"},
		{"italic bold 20px serif", "italic bold 20px serif"},
		{"small-caps italic 400 12px/2 Unknown Font, sans-serif", "italic small-caps 12px Unknown Font, sans-serif"},
		{`small-caps italic 400 12px/2 "Unknown Font #2", sans-serif`, `italic small-caps 12px "Unknown Font #2", sans-serif`},
		{`20px cursive,fantasy,monospace,sans-serif,serif,UnquotedFont,"QuotedFont\\\","`, `20px cursive, fantasy, monospace, sans-serif, serif, UnquotedFont, "QuotedFont\\\","`},
		{"50% serif", "5px serif"},
		{"2em serif", "20px serif"},
		{"italic 400 12px serif", "italic 12px serif"},
		{"italic 300 12px serif", "italic 300 12px serif"},
		{"bold 10px sans-serif", "bold 10px sans-serif"},
		{"condensed 10px sans-serif", "condensed 10px sans-serif"},
		{"12.5px serif", "12.5px serif"},
		{"calc(10px + 5px) serif", "15px serif"},
	}
	for _, tc := range cases {
		c := newCtx(10, 10)
		c.SetFont(tc.in)
		if got := c.Font(); got != tc.want {
			t.Errorf("font = %q → %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFontParseInvalid(t *testing.T) {
	for _, in := range []string{"", "20px", "bogus", "inherit", "10px {bogus}", "10px initial", "10px default", "10px inherit",
		"10px revert", "var(--x)", "var(--x, 10px serif)", "1em serif; background: green; margin: 10px", "20px font, 30px",
		"10px serif !important", "unset"} {
		c := newCtx(10, 10)
		c.SetFont("13px serif")
		c.SetFont(in)
		if got := c.Font(); got != "13px serif" {
			t.Errorf("font = %q changed value to %q", in, got)
		}
	}
}

func TestFontRelativeToElement(t *testing.T) {
	c := newCtx(10, 10)
	c.SetElementStyle(ElementStyle{FontSize: 144})
	c.SetFont("50% serif")
	if got := c.Font(); got != "72px serif" {
		t.Errorf("got %q", got)
	}
}

func TestFontSystem(t *testing.T) {
	c := newCtx(10, 10)
	c.SetFont("message-box")
	if c.Font() == "10px sans-serif" || c.Font() == "" {
		t.Errorf("system font not applied: %q", c.Font())
	}
}

func TestFontStretchAndVariant(t *testing.T) {
	c := newCtx(10, 10)
	c.SetFontStretch("ultra-condensed")
	if c.FontStretch() != "ultra-condensed" {
		t.Error(c.FontStretch())
	}
	c.SetFontStretch("Condensed") // case-sensitive enum
	if c.FontStretch() != "ultra-condensed" {
		t.Error(c.FontStretch())
	}
	c.SetFontVariantCaps("all-small-caps")
	if c.FontVariantCaps() != "all-small-caps" {
		t.Error(c.FontVariantCaps())
	}
	c.SetFontVariantCaps("nonsense")
	if c.FontVariantCaps() != "all-small-caps" {
		t.Error(c.FontVariantCaps())
	}
	c.SetFont("small-caps 10px serif")
	if c.FontVariantCaps() != "small-caps" || c.FontStretch() != "normal" {
		t.Error(c.FontVariantCaps(), c.FontStretch())
	}
	c.SetTextRendering("optimizeLegibility")
	if c.TextRendering() != "optimizeLegibility" {
		t.Error(c.TextRendering())
	}
	c.SetTextRendering("optimizelegibility")
	if c.TextRendering() != "optimizeLegibility" {
		t.Error(c.TextRendering())
	}
	c.SetFontKerning("none")
	if c.FontKerning() != "none" {
		t.Error(c.FontKerning())
	}
}

func TestSpacing(t *testing.T) {
	c := newCtx(10, 10)
	for _, tc := range []struct{ in, want string }{
		{"3px", "3px"}, {"-1px", "-1px"}, {"0", "0px"}, {"1em", "1em"}, {"10%", "1em"}, {"bogus", "1em"}, {"normal", "1em"}, {"5", "1em"},
	} {
		c.SetLetterSpacing(tc.in)
		if got := c.LetterSpacing(); got != tc.want {
			t.Errorf("letterSpacing %q → %q want %q", tc.in, got, tc.want)
		}
	}
	c.SetWordSpacing("12px")
	if c.WordSpacing() != "12px" {
		t.Error(c.WordSpacing())
	}
	// letter spacing widens text
	c.SetLetterSpacing("0px")
	w0 := c.MeasureText("abc").Width
	c.SetLetterSpacing("10px")
	w1 := c.MeasureText("abc").Width
	if !near2(w1-w0, 30, 0.01) {
		t.Errorf("letterSpacing: %v → %v", w0, w1)
	}
	c.SetLetterSpacing("0px")
	c.SetWordSpacing("7px")
	w2 := c.MeasureText("a b").Width
	c.SetWordSpacing("0px")
	w3 := c.MeasureText("a b").Width
	if !near2(w2-w3, 7, 0.01) {
		t.Errorf("wordSpacing: %v vs %v", w2, w3)
	}
}
