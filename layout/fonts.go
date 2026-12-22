package layout

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"browser/css"
	"browser/gfx/text"
)

// fontInfo is a matched face at a size with scaled metrics (px).
type fontInfo struct {
	face                  text.Face
	size                  float64
	ascent, descent, gap  float64
	xHeight, capHeight    float64
	ulPos, ulThick        float64
	strikePos, strikeThik float64
	space                 float64
	zeroW                 float64
}

func (f *fontInfo) normalLineHeight() float64 {
	return f.ascent + f.descent + f.gap
}

type fontKey struct {
	db      *text.FontDB
	dbGen   uint64 // FontDB generation (web fonts added later rematch)
	family  string
	weight  int
	style   text.Style
	stretch int
	size    float64
}

var (
	fontMu    sync.Mutex
	fontCache = map[fontKey]*fontInfo{}
)

func styleOf(cs *css.ComputedStyle) text.Style {
	switch cs.FontStyle.Kind {
	case css.FontStyleKindItalic:
		return text.StyleItalic
	case css.FontStyleKindOblique:
		return text.StyleOblique
	}
	return text.StyleNormal
}

func fontSizeOf(cs *css.ComputedStyle) float64 {
	s := cs.FontSize
	if !(s >= 0) || math.IsInf(s, 0) {
		return 16
	}
	if s > 10000 {
		s = 10000
	}
	return s
}

// font returns the font for a computed style.
func (l *lctx) font(cs *css.ComputedStyle) *fontInfo {
	size := fontSizeOf(cs)
	w := int(cs.FontWeight)
	if w <= 0 {
		w = 400
	}
	st := int(cs.FontStretch)
	if st <= 0 {
		st = 100
	}
	fam := ""
	if len(cs.FontFamily) == 1 {
		fam = cs.FontFamily[0]
	} else if len(cs.FontFamily) > 1 {
		fam = strings.Join(cs.FontFamily, "\x00")
	}
	key := fontKey{l.fonts, l.fontGen, fam, w, styleOf(cs), st, size}
	if f := l.fontLocal[key]; f != nil {
		return f
	}
	fontMu.Lock()
	f := fontCache[key]
	fontMu.Unlock()
	if f == nil {
		f = newFontInfo(l.fonts, cs.FontFamily, w, styleOf(cs), st, size)
		fontMu.Lock()
		if len(fontCache) > 4096 {
			clear(fontCache)
		}
		fontCache[key] = f
		fontMu.Unlock()
	}
	l.fontLocal[key] = f
	return f
}

func newFontInfo(db *text.FontDB, families []string, weight int, style text.Style, stretch int, size float64) *fontInfo {
	face := db.Match(families, weight, style, stretch)
	f := &fontInfo{face: face, size: size}
	if face == nil {
		f.ascent, f.descent = size*0.8, size*0.2
		f.space = size * 0.25
		f.zeroW = size * 0.5
		return f
	}
	m := text.MetricsAt(face, size)
	f.ascent, f.descent, f.gap = m.Ascent, m.Descent, m.LineGap
	if f.ascent+f.descent <= 0 {
		f.ascent, f.descent = size*0.8, size*0.2
	}
	f.xHeight = m.XHeight
	if f.xHeight <= 0 {
		f.xHeight = size * 0.5
	}
	f.capHeight = m.CapHeight
	if f.capHeight <= 0 {
		f.capHeight = size * 0.7
	}
	f.ulPos, f.ulThick = m.UnderlinePosition, m.UnderlineThickness
	if f.ulThick <= 0 {
		f.ulThick = math.Max(1, size/14)
	}
	if f.ulPos <= 0 {
		f.ulPos = size * 0.1
	}
	f.strikePos, f.strikeThik = m.StrikeoutPosition, m.StrikeoutThickness
	if f.strikePos >= 0 {
		f.strikePos = -f.xHeight / 2
	}
	if f.strikeThik <= 0 {
		f.strikeThik = f.ulThick
	}
	f.space = text.Measure(face, size, " ", text.ShapeOptions{})
	f.zeroW = text.Measure(face, size, "0", text.ShapeOptions{})
	return f
}

// measure returns the advance width of s in style cs.
func (l *lctx) measure(cs *css.ComputedStyle, s string) float64 {
	f := l.font(cs)
	if f.face == nil {
		return float64(len(s)) * f.size * 0.5
	}
	return text.Measure(f.face, f.size, s, l.shapeOpts(cs, false))
}

func (l *lctx) shapeOpts(cs *css.ComputedStyle, rtl bool) text.ShapeOptions {
	o := text.ShapeOptions{RTL: rtl, NoKerning: cs.FontKerning == css.FontKerningNone,
		NoLigatures: noLigatures(cs.FontVariantLigatures)}
	if !cs.LetterSpacing.IsNormal() {
		o.LetterSpacing = clampf(cs.LetterSpacing.ResolvePx(fontSizeOf(cs)))
	}
	if !cs.WordSpacing.IsNormal() {
		o.WordSpacing = clampf(cs.WordSpacing.ResolvePx(fontSizeOf(cs)))
	}
	return o
}

// lineHeight returns the used line-height of cs (px).
func (l *lctx) lineHeight(cs *css.ComputedStyle, f *fontInfo) float64 {
	switch cs.LineHeight.Kind {
	case css.LineHeightNumber:
		return clampf(cs.LineHeight.Value * f.size)
	case css.LineHeightLength:
		return clampf(cs.LineHeight.Value)
	}
	return f.normalLineHeight()
}

func itoa(i int) string { return strconv.Itoa(i) }

// noLigatures reports whether font-variant-ligatures turns off the
// standard ligatures.
func noLigatures(v string) bool {
	return v == "none" || strings.Contains(v, "no-common-ligatures")
}
