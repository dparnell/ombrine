package text

import (
	"unicode"
	"unicode/utf8"

	"browser/gfx"
	"browser/gfx/text/segment"
	"browser/internal/geom"
)

// ShapeOptions controls Shape.
type ShapeOptions struct {
	LetterSpacing float64 // px added after every character (CSS letter-spacing)
	WordSpacing   float64 // px added to word separators (CSS word-spacing)
	NoKerning     bool    // disable pair kerning (CSS font-kerning: none)
	// NoLigatures disables standard ligatures (CSS font-variant-ligatures:
	// none / no-common-ligatures). Ligatures are also off when
	// LetterSpacing is non-zero, as CSS requires.
	NoLigatures bool
	// RTL marks a right-to-left run (one bidi level run): characters with
	// the Bidi_Mirrored property are mirrored and glyphs are returned in
	// visual (left-to-right) order.
	RTL bool

	// Features are OpenType feature settings applied after the defaults
	// (CSS font-feature-settings, and the font-variant-* properties mapped
	// through FeaturesForVariant). Value 0 disables a feature, 1 enables
	// it, larger values select alternates.
	Features []Feature
	// Variations are variable-font axis settings (CSS
	// font-variation-settings), applied on top of the instance FontDB.Match
	// selected from font-weight/font-stretch/font-style.
	Variations []Variation
	// Language is a BCP 47 tag (the content language) used to select the
	// OpenType language system; empty means the script default.
	Language string
}

// Feature is one OpenType feature setting.
type Feature struct {
	Tag   string // 4-character OpenType feature tag, e.g. "liga", "smcp"
	Value int    // 0 = off, 1 = on, n = alternate n
}

// Variation is one variable-font axis setting.
type Variation struct {
	Tag   string // 4-character axis tag, e.g. "wght", "wdth", "opsz"
	Value float64
}

// Glyph is a positioned glyph.
type Glyph struct {
	Face    Face    // concrete face (after fallback); may carry synthetic flags
	ID      GlyphID // glyph index in Face
	Size    float64 // font size in px
	Cluster int     // byte offset in the source string of the character it renders
	X, Y    float64 // pen position relative to the run origin (Y is a baseline shift)
	Advance float64 // horizontal advance in px, including kerning and spacing
	// XOffset, YOffset displace the glyph from its pen position (px, y
	// down) without moving the pen: GPOS mark attachment, cursive
	// attachment, superscript positioning. Drawn at X+XOffset, Y+YOffset.
	XOffset, YOffset float64
}

// Glyphs is a shaped run in visual order.
type Glyphs []Glyph

// ShapedRun is the input of DrawText.
type ShapedRun = Glyphs

// Width returns the total advance of the run.
func (gs Glyphs) Width() float64 {
	w := 0.0
	for _, g := range gs {
		w += g.Advance
	}
	return w
}

// Path returns the outlines of all glyphs (user space, baseline origin at
// origin) as a single path to fill with NonZero. Synthetic bold and oblique
// are applied.
func (gs Glyphs) Path(origin geom.Point) *gfx.Path {
	out := &gfx.Path{}
	for _, g := range gs {
		appendGlyphPath(out, g, origin.X+g.X+g.XOffset, origin.Y+g.Y+g.YOffset)
	}
	return out
}

func appendGlyphPath(out *gfx.Path, g Glyph, x, y float64) {
	if g.Face == nil {
		return
	}
	p := g.Face.GlyphPath(g.ID)
	if p.Empty() {
		return
	}
	m := glyphTransform(g.Face, g.Size, x, y)
	bold, _ := syntheticFlags(g.Face)
	if bold {
		tp := p.Transformed(m)
		out.Append(embolden(tp, emboldenWidth(g.Size), gfx.DefaultTolerance), geom.Identity)
		return
	}
	out.Append(p, m)
}

// emboldenWidth returns the synthetic-bold stroke width for a font size in
// px (interpolating Skia's 1/24 at ≤9px to 1/32 at ≥36px).
func emboldenWidth(size float64) float64 {
	r := 1.0 / 24
	if size >= 36 {
		r = 1.0 / 32
	} else if size > 9 {
		t := (size - 9) / 27
		r = 1.0/24 + t*(1.0/32-1.0/24)
	}
	return size * r
}

// embolden returns p united with its stroke of width w (filled NonZero).
func embolden(p *gfx.Path, w, tol float64) *gfx.Path {
	if !(w > 0) {
		return p
	}
	sp := gfx.StrokeToPath(p, gfx.StrokeStyle{Width: w, Join: gfx.RoundJoin}, tol)
	// Stroke outlines have negative shoelace area; make them agree with the
	// glyph's outer contours so NonZero unites them.
	if pathArea(p) > 0 {
		sp = sp.Reversed()
	}
	out := p.Clone()
	out.Append(sp, geom.Identity)
	return out
}

// pathArea returns the signed shoelace area (x_i*y_{i+1} - x_{i+1}*y_i)/2.
func pathArea(p *gfx.Path) float64 {
	polys, _ := p.Flatten(0.5)
	a := 0.0
	for _, pts := range polys {
		for i := range pts {
			j := (i + 1) % len(pts)
			a += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
		}
	}
	return a / 2
}

// isDefaultIgnorable reports characters that render nothing and take no
// space (soft hyphen, zero-width spaces/joiners, bidi controls, variation
// selectors, BOM).
func isDefaultIgnorable(r rune) bool {
	switch {
	case r == 0xAD, r == 0x34F, r == 0x61C, r == 0x180E, r == 0xFEFF:
		return true
	case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2060 && r <= 0x206F:
		return true
	case r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0000 && r <= 0xE0FFF, r >= 0x1BCA0 && r <= 0x1BCA3:
		return true
	}
	return false
}

func isWordSeparator(r rune) bool {
	switch r {
	case ' ', 0xA0, 0x1361, 0x10100, 0x10101, 0x1039F, 0x1091F:
		return true
	}
	return false
}

func isMark(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc)
}

// fallbackFace is implemented by faces that can pick another face per rune.
type fallbackFace interface {
	FaceForRune(r rune) Face
}

// shapeSimple is the per-character shaper used for faces that are not
// backed by an OpenType font (cmap, pair kerning, simple ligatures).
func shapeSimple(face Face, size float64, s string, opts ShapeOptions) Glyphs {
	out := make(Glyphs, 0, utf8.RuneCountInString(s))
	fb, _ := face.(fallbackFace)
	primary := face
	if mf, ok := face.(*MatchedFace); ok {
		primary = mf.primary
	}
	var prev *Glyph
	pen := 0.0
	for i, r := range s {
		if r == '\t' {
			r = ' '
		}
		if isDefaultIgnorable(r) || r < 0x20 || (r >= 0x7F && r < 0xA0) {
			prev = nil
			continue
		}
		if opts.RTL {
			if m, ok := segment.MirrorRune(r); ok {
				r = m
			}
		}
		var f Face
		mark := isMark(r)
		if mark && prev != nil {
			if _, ok := prev.Face.GlyphIndex(r); ok {
				f = prev.Face
			}
		}
		if f == nil {
			if fb != nil {
				f = fb.FaceForRune(r)
			} else {
				f = primary
			}
		}
		gid, _ := f.GlyphIndex(r)
		adv := f.Advance(gid) * size
		cluster := i
		if mark && prev != nil {
			cluster = prev.Cluster
		}
		if prev != nil && !opts.NoKerning && baseFace(prev.Face) == baseFace(f) {
			if k := f.Kern(prev.ID, gid) * size; k != 0 {
				prev.Advance += k
				pen += k
			}
		}
		if !mark {
			adv += opts.LetterSpacing
		}
		if isWordSeparator(r) {
			adv += opts.WordSpacing
		}
		out = append(out, Glyph{Face: f, ID: gid, Size: size, Cluster: cluster, X: pen, Advance: adv})
		pen += adv
		prev = &out[len(out)-1]
	}
	if !opts.NoLigatures && opts.LetterSpacing == 0 && len(out) > 1 {
		out = applyLigatures(out, size)
	}
	if opts.RTL {
		for a, b := 0, len(out)-1; a < b; a, b = a+1, b-1 {
			out[a], out[b] = out[b], out[a]
		}
		x := 0.0
		for k := range out {
			out[k].X = x
			x += out[k].Advance
		}
	}
	return out
}

// Measure returns the advance width of s.
func Measure(face Face, size float64, s string, opts ShapeOptions) float64 {
	return Shape(face, size, s, opts).Width()
}

// LineMetrics are vertical metrics in px for a font size.
type LineMetrics struct {
	Ascent, Descent, LineGap, XHeight, CapHeight float64
	UnderlinePosition, UnderlineThickness        float64
	StrikeoutPosition, StrikeoutThickness        float64
}

// MetricsAt scales face metrics to size px.
func MetricsAt(face Face, size float64) LineMetrics {
	m := face.Metrics()
	return LineMetrics{
		Ascent: m.Ascent * size, Descent: m.Descent * size, LineGap: m.LineGap * size,
		XHeight: m.XHeight * size, CapHeight: m.CapHeight * size,
		UnderlinePosition: m.UnderlinePosition * size, UnderlineThickness: m.UnderlineThickness * size,
		StrikeoutPosition: m.StrikeoutPosition * size, StrikeoutThickness: m.StrikeoutThickness * size,
	}
}
