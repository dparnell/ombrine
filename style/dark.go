package style

import (
	"math"
	"strings"

	"browser/css"
	"browser/dom"
)

// Forced dark reading mode.
//
// When Resolver.ForcedDark is set, every computed style is passed through
// darken after the cascade and after the Override hook (CSS animations and
// transitions), so animated colours are remapped too and descendants
// inherit the remapped colours. The remap is idempotent: an inherited
// colour that was already remapped is left alone.
//
// Colours are remapped by perceived brightness (Y = .299R + .587G + .114B)
// per role, preserving hue (every role either mixes with a grey of the
// same channel offset, scales all channels by one factor or mixes with
// white, which keep the ratios of the channel differences) and alpha:
//
//   - text (color, text decoration, caret, -webkit-text-fill/stroke, SVG
//     fill/stroke/stop/flood): Y < 180 is mixed with white up to Y = 200.
//   - background (background-color, gradient stops in background-image):
//     Y > 80 becomes a dark grey of brightness 26 + (255-Y)/4 plus a
//     reduced chroma, so light surfaces get dark and darker ones slightly
//     lighter.
//   - border (border/outline/column-rule colours, box and text shadows):
//     Y > 110 is scaled down to Y = 95.
//
// Images (url(), image-set()) are never touched. A page is left alone when
// it already supports dark: the root's color-scheme includes dark, a
// <meta name=color-scheme> mentions dark, or an author sheet has rules for
// (prefers-color-scheme: dark) (the engine sets PrefersDark in the media
// environment in forced dark mode, so those rules apply).

const (
	darkCanvasR, darkCanvasG, darkCanvasB = 26, 28, 32
)

func brightness(c css.Color) float64 {
	return (299*float64(c.R) + 587*float64(c.G) + 114*float64(c.B)) / 1000
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

type darkRole uint8

const (
	roleText darkRole = iota
	roleBackground
	roleBorder
)

// DarkColor remaps c for role (exported for tests and tools): 0 text, 1
// background, 2 border.
func DarkColor(c css.Color, role int) css.Color { return darkColor(c, darkRole(role)) }

func darkColor(c css.Color, role darkRole) css.Color {
	if c.A == 0 {
		return c
	}
	y := brightness(c)
	r, g, b := float64(c.R), float64(c.G), float64(c.B)
	switch role {
	case roleText:
		if y >= 180 {
			return c
		}
		m := (200 - y) / (255 - y)
		r, g, b = r+(255-r)*m, g+(255-g)*m, b+(255-b)*m
	case roleBackground:
		if y <= 80 {
			return c
		}
		target := 26 + (255-y)/4
		k := 0.35
		mn, mx := math.Min(r, math.Min(g, b)), math.Max(r, math.Max(g, b))
		// keep every channel in range so the hue is not distorted by clamping
		if y-mn > 0 {
			k = math.Min(k, target/(y-mn))
		}
		if mx-y > 0 {
			k = math.Min(k, (255-target)/(mx-y))
		}
		r, g, b = target+k*(r-y), target+k*(g-y), target+k*(b-y)
	case roleBorder:
		if y <= 110 {
			return c
		}
		s := 95 / y
		r, g, b = r*s, g*s, b*s
	}
	return css.Color{R: clampByte(r), G: clampByte(g), B: clampByte(b), A: c.A, Current: c.Current}
}

func darkPaint(p css.Paint) css.Paint {
	if p.Kind == css.PaintColor || p.HasFallback {
		p.Color = darkColor(p.Color, roleText)
	}
	return p
}

func darkShadows(s []css.Shadow) []css.Shadow {
	if len(s) == 0 {
		return s
	}
	out := make([]css.Shadow, len(s))
	for i, sh := range s {
		sh.Color = darkColor(sh.Color, roleBorder)
		out[i] = sh
	}
	return out
}

func darkStops(st []css.ColorStop) []css.ColorStop {
	out := make([]css.ColorStop, len(st))
	for i, s := range st {
		if !s.Hint {
			s.Color = darkColor(s.Color, roleBackground)
		}
		out[i] = s
	}
	return out
}

// darkImage remaps the colour stops of gradients; url() images and image
// sets are returned unchanged.
func darkImage(im css.Image) css.Image {
	switch g := im.(type) {
	case *css.LinearGradient:
		c := *g
		c.Stops = darkStops(g.Stops)
		return &c
	case *css.RadialGradient:
		c := *g
		c.Stops = darkStops(g.Stops)
		return &c
	case *css.ConicGradient:
		c := *g
		c.Stops = darkStops(g.Stops)
		return &c
	}
	return im
}

// darken returns a remapped copy of cs (cs itself is never modified).
func darken(cs *css.ComputedStyle) *css.ComputedStyle {
	d := cs.Clone()
	d.Color = darkColor(cs.Color, roleText)
	d.TextDecorationColor = darkColor(cs.TextDecorationColor, roleText)
	if !cs.CaretColor.Auto {
		d.CaretColor.Color = darkColor(cs.CaretColor.Color, roleText)
	}
	d.WebkitTextFillColor = darkColor(cs.WebkitTextFillColor, roleText)
	d.WebkitTextStrokeColor = darkColor(cs.WebkitTextStrokeColor, roleText)
	d.Fill = darkPaint(cs.Fill)
	d.Stroke = darkPaint(cs.Stroke)
	d.StopColor = darkColor(cs.StopColor, roleText)
	d.FloodColor = darkColor(cs.FloodColor, roleText)

	d.BackgroundColor = darkColor(cs.BackgroundColor, roleBackground)
	for i, im := range cs.BackgroundImage {
		if im == nil {
			continue
		}
		if n := darkImage(im); n != im {
			if &d.BackgroundImage[0] == &cs.BackgroundImage[0] {
				d.BackgroundImage = append([]css.Image(nil), cs.BackgroundImage...)
			}
			d.BackgroundImage[i] = n
		}
	}

	d.BorderTopColor = darkColor(cs.BorderTopColor, roleBorder)
	d.BorderRightColor = darkColor(cs.BorderRightColor, roleBorder)
	d.BorderBottomColor = darkColor(cs.BorderBottomColor, roleBorder)
	d.BorderLeftColor = darkColor(cs.BorderLeftColor, roleBorder)
	d.OutlineColor = darkColor(cs.OutlineColor, roleBorder)
	d.ColumnRuleColor = darkColor(cs.ColumnRuleColor, roleBorder)
	d.BoxShadow = darkShadows(cs.BoxShadow)
	d.TextShadow = darkShadows(cs.TextShadow)
	return d
}

// applyDark is the forced-dark post-pass for element e (after Override).
func (r *Resolver) applyDark(e *dom.Node, cs *css.ComputedStyle) *css.ComputedStyle {
	if r.Doc != nil && e == r.Doc.DocumentElement() {
		r.darkSkip = r.pageIsDark(cs)
		r.darkRoot = nil
		if r.darkSkip {
			return cs
		}
		d := darken(cs)
		if d.BackgroundColor.A == 0 && !hasBgImage(d) {
			// the canvas would stay white: paint it dark unless the body
			// has a background of its own (propagated to the canvas)
			d.BackgroundColor = css.Color{R: darkCanvasR, G: darkCanvasG, B: darkCanvasB, A: 255}
			r.darkRoot = d
		}
		return d
	}
	if r.darkSkip {
		return cs
	}
	d := darken(cs)
	if root := r.darkRoot; root != nil && e.IsHTMLElement("body") && e.Parent == r.Doc.DocumentElement() {
		// the body's background propagates to the canvas: drop the
		// root's synthesized one (root is our own clone, so this is safe)
		if d.BackgroundColor.A != 0 || hasBgImage(d) {
			root.BackgroundColor = css.Color{}
		}
		r.darkRoot = nil
	}
	return d
}

func hasBgImage(cs *css.ComputedStyle) bool {
	for _, im := range cs.BackgroundImage {
		if im != nil {
			return true
		}
	}
	return false
}

// pageIsDark reports whether the page supports a dark scheme itself.
func (r *Resolver) pageIsDark(root *css.ComputedStyle) bool {
	for _, s := range root.ColorScheme.Schemes {
		if strings.EqualFold(s, "dark") {
			return true
		}
	}
	if r.sheetDarkVer != r.sheetsVersion || r.sheetsVersion == 0 {
		r.sheetDark = sheetsHaveDark(r.authorSheets)
		r.sheetDarkVer = r.sheetsVersion
	}
	if r.sheetDark {
		return true
	}
	return metaColorSchemeDark(r.Doc)
}

func metaColorSchemeDark(doc *dom.Document) bool {
	head := doc.Head()
	if head == nil {
		return false
	}
	for c := head.FirstChild; c != nil; c = c.NextSibling {
		if c.IsHTMLElement("meta") {
			if name, _ := c.GetAttribute("name"); strings.EqualFold(strings.TrimSpace(name), "color-scheme") {
				content, _ := c.GetAttribute("content")
				for _, f := range strings.Fields(strings.ToLower(content)) {
					if f == "dark" {
						return true
					}
				}
			}
		}
	}
	return false
}

// sheetsHaveDark reports whether any sheet has rules conditioned on
// (prefers-color-scheme: dark).
func sheetsHaveDark(sheets []*css.Stylesheet) bool {
	seen := map[*css.Stylesheet]bool{}
	budget := 100000
	var sheet func(s *css.Stylesheet, depth int) bool
	var rules func(rs []css.Rule, depth int) bool
	sheet = func(s *css.Stylesheet, depth int) bool {
		if s == nil || seen[s] || depth > 32 {
			return false
		}
		seen[s] = true
		return mediaDark(s.Media) || rules(s.Rules, depth+1)
	}
	rules = func(rs []css.Rule, depth int) bool {
		if depth > 64 {
			return false
		}
		for _, r := range rs {
			budget--
			if budget < 0 {
				return false
			}
			switch r := r.(type) {
			case *css.MediaRule:
				if mediaDark(r.Media) && len(r.Rules) > 0 {
					return true
				}
				if rules(r.Rules, depth+1) {
					return true
				}
			case *css.ImportRule:
				if r.Sheet != nil && (mediaDark(r.Media) || sheet(r.Sheet, depth+1)) {
					return true
				}
			case *css.SupportsRule:
				if rules(r.Rules, depth+1) {
					return true
				}
			case *css.LayerBlockRule:
				if rules(r.Rules, depth+1) {
					return true
				}
			case *css.ContainerRule:
				if rules(r.Rules, depth+1) {
					return true
				}
			case *css.ScopeRule:
				if rules(r.Rules, depth+1) {
					return true
				}
			case *css.StyleRule:
				if len(r.Rules) > 0 && rules(r.Rules, depth+1) {
					return true
				}
			}
		}
		return false
	}
	for _, s := range sheets {
		if sheet(s, 0) {
			return true
		}
	}
	return false
}

func mediaDark(l css.MediaQueryList) bool {
	for _, q := range l {
		if q != nil && !q.Not && condDark(q.Cond, 0) {
			return true
		}
	}
	return false
}

func condDark(c *css.MediaCondition, depth int) bool {
	if c == nil || depth > 32 {
		return false
	}
	switch c.Kind {
	case css.MCFeature:
		f := c.Feature
		if f == nil || f.Name != "prefers-color-scheme" {
			return false
		}
		for _, v := range []*css.MediaValue{f.Value1, f.Value2} {
			if v != nil && strings.EqualFold(v.Ident, "dark") {
				return true
			}
		}
	case css.MCNot:
		return false
	default:
		for _, a := range c.Args {
			if condDark(a, depth+1) {
				return true
			}
		}
	}
	return false
}

// PostCompute applies the resolver's post-cascade passes (Override, then
// the forced dark remap) to a style computed outside the resolver, e.g.
// by the SVG styler for SVG descendants. It returns cs or a modified copy.
func (r *Resolver) PostCompute(n *dom.Node, cs *css.ComputedStyle) *css.ComputedStyle {
	if cs == nil {
		return nil
	}
	if r.Override != nil {
		if o := r.Override(n, cs); o != nil {
			cs = o
		}
	}
	if r.ForcedDark && !r.darkSkip {
		cs = darken(cs)
	}
	return cs
}
