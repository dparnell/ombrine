package canvas

import (
	"strconv"
	"strings"
	"sync"

	"browser/css"
)

// This file adapts the css package for the canvas' needs: parsing the font
// shorthand, CSS colors, <length>s and <filter-value-list>s, resolving
// relative units the way the canvas spec requires (against the canvas
// element's font, or 10px sans-serif when there is none).
//
// The css package has no standalone "compute this shorthand" API, so we run
// a declaration block through css.Engine.Compute against a dummy element
// whose parent style carries the base font.

// cssElem is a minimal css.Element with no attributes or relatives.
type cssElem struct{}

func (cssElem) LocalName() string               { return "canvas" }
func (cssElem) Namespace() string               { return "http://www.w3.org/1999/xhtml" }
func (cssElem) ID() string                      { return "" }
func (cssElem) HasClass(string) bool            { return false }
func (cssElem) Attr(string) (string, bool)      { return "", false }
func (cssElem) Parent() css.Element             { return nil }
func (cssElem) PrevElementSibling() css.Element { return nil }
func (cssElem) NextElementSibling() css.Element { return nil }
func (cssElem) FirstElementChild() css.Element  { return nil }
func (cssElem) LastElementChild() css.Element   { return nil }
func (cssElem) IsRoot() bool                    { return false }
func (cssElem) IsEmpty() bool                   { return true }
func (cssElem) State(css.ElementState) bool     { return false }
func (cssElem) Lang() string                    { return "" }

var (
	cssMu     sync.Mutex
	cssEngine *css.Engine
)

// maxCSSInput bounds strings handed to the css parser.
const maxCSSInput = 4096

// cssSafe rejects inputs that must not be treated as a single property
// value: anything that could terminate the declaration or inject another
// one, CSS-wide keywords and substitution functions.
func cssSafe(s string) bool {
	if len(s) > maxCSSInput || strings.TrimSpace(s) == "" {
		return false
	}
	for _, t := range css.Tokenize(s) {
		switch t.Type {
		case css.SemicolonToken, css.LeftBraceToken, css.RightBraceToken, css.BadStringToken, css.BadURLToken:
			return false
		case css.DelimToken:
			if t.Delim('!') {
				return false
			}
		case css.FunctionToken:
			switch strings.ToLower(t.Value) {
			case "var", "env", "attr", "inherit", "initial":
				return false
			}
		case css.IdentToken:
			switch strings.ToLower(t.Value) {
			case "inherit", "initial", "unset", "revert", "revert-layer", "default":
				return false
			}
		}
	}
	return true
}

// computeDecls computes the declarations in src ("prop: value") against a
// parent whose font is base. ok is false when prop did not parse.
func computeDecls(prop, value string, base *fontSpec) (*css.ComputedStyle, bool) {
	if !cssSafe(value) {
		return nil, false
	}
	blk := css.ParseDeclarationBlock(prop + ": " + value)
	if blk.Length() == 0 {
		return nil, false
	}
	cssMu.Lock()
	defer cssMu.Unlock()
	if cssEngine == nil {
		cssEngine = css.NewEngine(nil)
	}
	parent := parentStyle(base)
	cs := cssEngine.Compute(cssElem{}, blk.Declarations(), parent, css.PseudoNone)
	return cs, cs != nil
}

// parentStyle returns a computed style carrying base's font. It is computed
// from explicit declarations (rather than by patching InitialStyle) so the
// css package does not treat the size as the "medium" keyword. Caller holds
// cssMu.
func parentStyle(base *fontSpec) *css.ComputedStyle {
	if base == nil {
		return css.InitialStyle()
	}
	key := base.serialize()
	if parentCache.key == key && parentCache.cs != nil {
		return parentCache.cs
	}
	fams := make([]string, len(base.Families))
	for i, f := range base.Families {
		fams[i] = serializeFamily(f)
	}
	src := "font-size: " + css.FormatNumber(base.Size) + "px; font-family: " + strings.Join(fams, ", ") +
		"; font-weight: " + strconv.Itoa(base.Weight)
	blk := css.ParseDeclarationBlock(src)
	cs := cssEngine.Compute(cssElem{}, blk.Declarations(), css.InitialStyle(), css.PseudoNone)
	if cs == nil {
		cs = css.InitialStyle()
	}
	parentCache.key, parentCache.cs = key, cs
	return cs
}

var parentCache struct {
	key string
	cs  *css.ComputedStyle
}
