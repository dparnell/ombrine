// Command shapedemo renders a text shaping showcase (complex scripts,
// emoji, kerning, ligatures, variable weights) to a PNG.
//
//	go run ./gfx/text/cmd/shapedemo -o /tmp/out.png [-contrast 0.25]
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"browser/gfx"
	"browser/gfx/text"
	"browser/internal/geom"
)

func main() {
	out := flag.String("o", "shapedemo.png", "output PNG path")
	contrast := flag.Float64("contrast", text.SmallTextContrast, "small-text contrast boost (0 = linear coverage)")
	varFont := flag.String("varfont", "", "variable font for the weight row (default: gfx/text/testdata/otvar_hvar.ttf)")
	flag.Parse()
	text.SmallTextContrast = *contrast

	const W, H = 1100, 1080
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	c := gfx.NewCanvas(img)
	c.FillRect(geom.RectXYWH(0, 0, W, H), gfx.SolidRGBA(255, 255, 255, 255))
	black := gfx.SolidRGBA(20, 20, 20, 255)
	gray := gfx.SolidRGBA(120, 120, 120, 255)

	db := text.NewFontDB()
	sans := db.Match([]string{"DejaVu Sans"}, 400, text.StyleNormal, 100)
	serif := db.Match([]string{"FreeSerif", "DejaVu Serif"}, 400, text.StyleNormal, 100)
	lato := db.Match([]string{"Lato", "DejaVu Sans"}, 400, text.StyleNormal, 100)
	cjk := db.Match([]string{"Noto Sans CJK KR", "Noto Sans CJK JP"}, 400, text.StyleNormal, 100)

	y := 16.0
	label := func(s string) {
		y += 18
		run := text.Shape(sans, 12, s, text.ShapeOptions{})
		text.DrawText(c, run, geom.Pt(16, y), gray)
		y += 4
	}
	line := func(f text.Face, size float64, s string, o text.ShapeOptions) {
		run := text.Shape(f, size, s, o)
		y += size * 1.25
		x := 24.0
		if o.RTL {
			x = W - 24 - run.Width()
		}
		text.DrawText(c, run, geom.Pt(x, y), black)
		y += size * 0.3
	}

	label("Kerning and ligatures (DejaVu Sans / Lato): default vs. kern=0, liga=0")
	line(sans, 30, "AVATAR Type WAVE  office ffi fl  Tŷ", text.ShapeOptions{})
	line(sans, 30, "AVATAR Type WAVE  office ffi fl  Tŷ", text.ShapeOptions{NoKerning: true, NoLigatures: true})
	line(lato, 30, "Affine office “quoted” fi fl ffl — Lato", text.ShapeOptions{})
	label("Combining marks: e + U+0301, a + U+0308 + U+0323, q + U+0303 (composed or GPOS-positioned)")
	line(sans, 30, "e\u0301 a\u0308\u0323 q\u0303 n\u0303 Ç\u0327", text.ShapeOptions{})

	label("Arabic (DejaVu Sans, FreeSerif): joining, lam-alef, harakat (RTL)")
	line(sans, 34, "مرحبا بالعالم — لا إله", text.ShapeOptions{RTL: true})
	line(serif, 34, "بِسْمِ ٱللَّٰهِ ٱلرَّحْمَٰنِ ٱلرَّحِيمِ", text.ShapeOptions{RTL: true})
	label("Hebrew with points (RTL)")
	line(serif, 30, "בְּרֵאשִׁית בָּרָא אֱלֹהִים", text.ShapeOptions{RTL: true})

	label("Devanagari, Bengali, Tamil (FreeSerif): reph, half forms, pre-base matras, conjuncts")
	line(serif, 34, "हिन्दी कर्म क्षत्रिय श्री द्ध  नमस्ते दुनिया", text.ShapeOptions{})
	line(serif, 34, "রবীন্দ্রনাথ ঠাকুর কৌ ক্র  தமிழ் தொ", text.ShapeOptions{})
	label("Thai / Lao: stacked marks, sara am")
	line(serif, 34, "สวัสดีครับ น้ำ ที่นี่  ", text.ShapeOptions{})
	label("Korean (Noto Sans CJK): precomposed and conjoining jamo")
	line(cjk, 30, "안녕하세요 한국어 \u1112\u1161\u11AB\u1100\u1173\u11AF", text.ShapeOptions{})

	label("Emoji (Noto Color Emoji, CBDT): VS16, skin tones, ZWJ sequences, flags, keycaps")
	line(sans, 34, "Hi 😀 👍🏽 👨‍👩‍👧 🏳️‍🌈 🇫🇷🇯🇵 1️⃣ ❤️ vs ❤︎", text.ShapeOptions{})

	vf := *varFont
	if vf == "" {
		_, file, _, _ := runtime.Caller(0)
		vf = filepath.Join(filepath.Dir(file), "..", "..", "testdata", "otvar_hvar.ttf")
	}
	if data, err := os.ReadFile(vf); err == nil {
		if face, err := db.AddWebFont("DemoVar", data, text.WebFontDescriptor{}); err == nil {
			label("Variable font (fvar/gvar/HVAR, generated test font): wght 100 → 900")
			y += 34
			x := 24.0
			for _, w := range []float64{100, 300, 400, 600, 800, 900} {
				inst := text.Instance(face, []text.Variation{{Tag: "wght", Value: w}})
				run := text.Shape(inst, 34, "BOAC ", text.ShapeOptions{})
				text.DrawText(c, run, geom.Pt(x, y), black)
				text.DrawText(c, text.Shape(sans, 11, fmt.Sprintf("wght %.0f", w), text.ShapeOptions{}), geom.Pt(x, y+16), gray)
				x += run.Width() + 20
			}
			y += 26
		}
	}

	label("Small text, DejaVu Sans 12/13/14px (small-text contrast " + fmt.Sprint(text.SmallTextContrast) + ")")
	for _, s := range []float64{12, 13, 14} {
		line(sans, s, "The quick brown fox jumps over the lazy dog. Ünïcödé 0123456789 — Ελληνικά кириллица", text.ShapeOptions{})
	}

	w, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(w, img.SubImage(image.Rect(0, 0, W, min(H, int(y)+16)))); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", *out)
}
