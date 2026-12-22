package css

import (
	"strings"
)

// makeFontFace decodes @font-face descriptors. A rule without a valid
// font-family or src is still returned (so CSSOM can see it) but has no
// sources and is ignored by font loading.
func (p *parser) makeFontFace(decls []Declaration) Rule {
	base := ""
	if p.sheet != nil {
		base = p.sheet.BaseURL
	}
	return buildFontFace(decls, base)
}

func buildFontFace(decls []Declaration, base string) *FontFaceRule {
	r := &FontFaceRule{Decls: decls, WeightMin: 400, WeightMax: 400, StretchMin: 100, StretchMax: 100,
		Style: FontStyle{Kind: FontStyleKindNormal}, Display: "auto", BaseURL: base}
	for i := range decls {
		d := &decls[i]
		v := trimWS(d.Value)
		cur := &vcur{v: v, base: base}
		switch asciiLower(d.Name) {
		case "font-family":
			if fams, ok := listP(fontFamilyItem)(cur); ok && cur.done() {
				if l := fams.([]string); len(l) == 1 {
					r.Family = l[0]
				}
			}
		case "src":
			r.Sources = parseFontSrc(v, base)
		case "font-weight":
			lo, hi, ok := rangePair(cur, func(c *vcur) (float64, bool) {
				if k, ok := c.keyword("normal", "bold"); ok {
					if k == "bold" {
						return 700, true
					}
					return 400, true
				}
				if _, ok := c.keyword("auto"); ok {
					return 400, true
				}
				n, ok := parseNumberCV(c.peek())
				if !ok || n < 1 || n > 1000 {
					return 0, false
				}
				c.i++
				return n, true
			})
			if ok {
				r.WeightMin, r.WeightMax = lo, hi
			}
		case "font-stretch", "font-width":
			lo, hi, ok := rangePair(cur, func(c *vcur) (float64, bool) {
				if _, ok := c.keyword("auto"); ok {
					return 100, true
				}
				return fontStretchItem(c, false)
			})
			if ok {
				r.StretchMin, r.StretchMax = lo, hi
			}
		case "font-style":
			if fs, ok := fontStyleItem(cur); ok {
				// "oblique a b" ranges: keep the first angle
				if !cur.done() {
					if _, ok := parseAngleCV(cur.peek(), false); ok {
						cur.i++
					}
				}
				if cur.done() {
					r.Style = fs
				}
			}
		case "unicode-range":
			r.UnicodeRange = parseUnicodeRanges(rawText(d.Value))
		case "font-display":
			if k, ok := cur.keyword("auto", "block", "swap", "fallback", "optional"); ok && cur.done() {
				r.Display = k
			}
		}
	}
	return r
}

func rangePair(c *vcur, item func(*vcur) (float64, bool)) (float64, float64, bool) {
	lo, ok := item(c)
	if !ok {
		return 0, 0, false
	}
	hi := lo
	if !c.done() {
		if hi, ok = item(c); !ok {
			return 0, 0, false
		}
	}
	if !c.done() {
		return 0, 0, false
	}
	if hi < lo {
		lo, hi = hi, lo
	}
	return lo, hi, true
}

// parseFontSrc parses the src descriptor; invalid entries are skipped.
func parseFontSrc(v []ComponentValue, base string) []FontSource {
	var out []FontSource
	for _, part := range splitCommas(v) {
		part = trimWS(part)
		if len(part) == 0 {
			continue
		}
		c := &vcur{v: part, base: base}
		var src FontSource
		first := c.peek()
		switch {
		case first.IsFunction("local"):
			c.i++
			args := trimWS(first.Children)
			if len(args) == 1 && args[0].Type == StringToken {
				src.Local = args[0].Value
			} else {
				var names []string
				okNames := true
				for _, a := range args {
					switch a.Type {
					case IdentToken:
						names = append(names, a.Value)
					case WhitespaceToken:
					default:
						okNames = false
					}
				}
				if !okNames || len(names) == 0 {
					continue
				}
				src.Local = strings.Join(names, " ")
			}
		default:
			u, ok := urlItem(c)
			if !ok {
				continue
			}
			src.URL = u
		}
		valid := true
		for !c.done() {
			f := c.next()
			switch {
			case f.IsFunction("format"):
				args := trimWS(f.Children)
				if len(args) >= 1 && (args[0].Type == StringToken || args[0].Type == IdentToken) {
					src.Format = asciiLower(args[0].Value)
				} else {
					valid = false
				}
			case f.IsFunction("tech"):
				for _, a := range trimWS(f.Children) {
					if a.Type == IdentToken {
						src.Tech = append(src.Tech, asciiLower(a.Value))
					}
				}
			default:
				valid = false
			}
		}
		if !valid || (src.URL == "" && src.Local == "") {
			continue
		}
		out = append(out, src)
		if len(out) > 64 {
			break
		}
	}
	return out
}

// parseUnicodeRanges parses a unicode-range descriptor value.
func parseUnicodeRanges(s string) []UnicodeRange {
	t := NewTokenizerOpts(s, TokenizerOptions{UnicodeRange: true})
	var out []UnicodeRange
	expectComma := false
	for n := 0; n < 10000; n++ {
		tok := t.Next()
		switch tok.Type {
		case EOFToken:
			return out
		case WhitespaceToken:
		case CommaToken:
			if !expectComma {
				return nil
			}
			expectComma = false
		case UnicodeRangeToken:
			if expectComma || tok.RangeStart > tok.RangeEnd || tok.RangeEnd > 0x10FFFF {
				return nil
			}
			out = append(out, UnicodeRange{Lo: tok.RangeStart, Hi: tok.RangeEnd})
			expectComma = true
		default:
			return nil
		}
	}
	return out
}

// rawText concatenates token representations without the separating
// comments SerializeValue inserts (for re-tokenizing with other options).
func rawText(v []ComponentValue) string {
	var b strings.Builder
	var walk func(v []ComponentValue, depth int)
	walk = func(v []ComponentValue, depth int) {
		if depth > maxCVDepth {
			return
		}
		for i := range v {
			v[i].Token.write(&b)
			switch v[i].Type {
			case FunctionToken, LeftParenToken, LeftBracketToken, LeftBraceToken:
				walk(v[i].Children, depth+1)
				closer := Token{Type: mirror(v[i].Type)}
				closer.write(&b)
			}
		}
	}
	walk(v, 0)
	return b.String()
}
