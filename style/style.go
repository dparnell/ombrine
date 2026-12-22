// Package style glues the DOM to the CSS engine: it adapts dom nodes to
// css.Element, installs the querySelector hook, collects the document's
// author style sheets and computes (and caches) ComputedStyle per node.
//
// Consumers: layout (box generation), svg (presentation styles), webapi
// (getComputedStyle, querySelector, element.style).
package style

import (
	"strings"

	"browser/css"
	"browser/dom"
)

// el wraps a dom adapter so it satisfies css.Element. One pointer: converting
// to the interface does not allocate, and it is comparable.
type el struct{ a *dom.ElementAdapter }

// Element returns n as a css.Element, or nil when n is not an element.
func Element(n *dom.Node) css.Element {
	a := n.Adapter()
	if a == nil {
		return nil
	}
	return el{a}
}

// Node returns the dom node behind a css.Element created by this package.
func Node(e css.Element) *dom.Node {
	if w, ok := e.(el); ok {
		return w.a.Node()
	}
	return nil
}

func wrap(a *dom.ElementAdapter) css.Element {
	if a == nil {
		return nil
	}
	return el{a}
}

func (e el) LocalName() string                  { return e.a.LocalName() }
func (e el) Namespace() string                  { return e.a.Namespace() }
func (e el) ID() string                         { return e.a.ID() }
func (e el) HasClass(name string) bool          { return e.a.HasClass(name) }
func (e el) Attr(name string) (string, bool)    { return e.a.Attr(name) }
func (e el) AttrNS(ns, l string) (string, bool) { return e.a.AttrNS(ns, l) }
func (e el) Parent() css.Element                { return wrap(e.a.Parent()) }
func (e el) PrevElementSibling() css.Element    { return wrap(e.a.PrevElementSibling()) }
func (e el) NextElementSibling() css.Element    { return wrap(e.a.NextElementSibling()) }
func (e el) FirstElementChild() css.Element     { return wrap(e.a.FirstElementChild()) }
func (e el) LastElementChild() css.Element      { return wrap(e.a.LastElementChild()) }
func (e el) IsRoot() bool                       { return e.a.IsRoot() }
func (e el) IsEmpty() bool                      { return e.a.IsEmpty() }
func (e el) State(s css.ElementState) bool      { return e.a.StateByName(s.String()) }
func (e el) Lang() string                       { return e.a.Lang() }
func (e el) IsHTML() bool                       { return e.a.IsHTML() }

// InstallSelectorHook wires dom's querySelector family to the css selector
// engine. Safe to call more than once.
func InstallSelectorHook() {
	dom.CompileSelector = func(sel string, scope *dom.Node) (dom.Selector, error) {
		list, err := css.ParseSelector(sel)
		if err != nil {
			return nil, &dom.DOMException{Name: "SyntaxError", Message: "'" + sel + "' is not a valid selector"}
		}
		ctx := &css.MatchContext{Scope: Element(scope)}
		if scope != nil && scope.OwnerDocument != nil {
			ctx.Quirks = scope.OwnerDocument.Mode == dom.Quirks
		}
		return dom.SelectorFunc(func(n *dom.Node) bool {
			e := Element(n)
			return e != nil && list.MatchesContext(e, ctx)
		}), nil
	}
}

func init() { InstallSelectorHook() }

// Resolver computes and caches styles for one document. Author sheets come
// from <style> elements (parsed here) and <link rel=stylesheet> sheets that
// the engine fetches and hands over with SetLinkedSheet. Not goroutine-safe.
type Resolver struct {
	Doc    *dom.Document
	Engine *css.Engine

	// Override, if set, post-processes every computed element style before
	// it is cached and before descendants inherit from it. It returns cs
	// itself or a modified copy and must not mutate cs. anim.Timeline.Apply
	// implements it (CSS animations and transitions).
	Override func(n *dom.Node, cs *css.ComputedStyle) *css.ComputedStyle

	version uint64 // doc.Version the cache corresponds to
	cache   map[*dom.Node]*css.ComputedStyle
	pseudo  map[pseudoKey]*css.ComputedStyle
	inline  map[string][]css.Declaration

	linked        map[*dom.Node]*css.Stylesheet // <link> element -> parsed sheet
	styleCache    map[*dom.Node]styleSheetEntry
	sheetsVersion uint64
	extra         []*css.Stylesheet // e.g. adopted / injected sheets
}

type pseudoKey struct {
	n *dom.Node
	p css.PseudoElement
}

type styleSheetEntry struct {
	text  string
	sheet *css.Stylesheet
}

// NewResolver creates a resolver for doc with the default HTML UA sheet.
func NewResolver(doc *dom.Document) *Resolver {
	eng := css.NewEngine(css.DefaultUAStylesheet())
	r := &Resolver{
		Doc:        doc,
		Engine:     eng,
		linked:     map[*dom.Node]*css.Stylesheet{},
		styleCache: map[*dom.Node]styleSheetEntry{},
		inline:     map[string][]css.Declaration{},
	}
	hc := &hintCache{m: map[string][]css.Declaration{}}
	eng.PresentationalHints = func(e css.Element) []css.Declaration {
		return hc.parse(Hints(Node(e)))
	}
	r.Invalidate()
	return r
}

// SetMedia sets the media environment (viewport size, DPR, preferences).
func (r *Resolver) SetMedia(m css.MediaEnv) {
	r.Engine.SetMedia(m)
	r.Invalidate()
}

// SetLinkedSheet records the parsed sheet for a <link rel=stylesheet>
// element (nil removes it).
func (r *Resolver) SetLinkedSheet(link *dom.Node, s *css.Stylesheet) {
	if s == nil {
		delete(r.linked, link)
	} else {
		r.linked[link] = s
	}
	r.sheetsVersion = 0
	r.Invalidate()
}

// SetExtraSheets sets additional author sheets appended after the
// document's own (constructed/adopted sheets, user-agent injected CSS).
func (r *Resolver) SetExtraSheets(s []*css.Stylesheet) {
	r.extra = s
	r.sheetsVersion = 0
	r.Invalidate()
}

// InvalidateStyles drops the cached computed styles but keeps the parsed
// sheets and the selector index (cheap; used after animated values change).
func (r *Resolver) InvalidateStyles() {
	r.cache = map[*dom.Node]*css.ComputedStyle{}
	r.pseudo = map[pseudoKey]*css.ComputedStyle{}
}

// Invalidate drops all cached computed styles.
func (r *Resolver) Invalidate() {
	r.cache = map[*dom.Node]*css.ComputedStyle{}
	r.pseudo = map[pseudoKey]*css.ComputedStyle{}
	r.version = r.Doc.Version
	r.Engine.Invalidate()
}

// sync re-collects sheets and drops caches when the document changed.
// TODO(perf): incremental invalidation driven by mutation records.
func (r *Resolver) sync() {
	if r.Doc.Version == r.version && r.sheetsVersion == r.Doc.Version && r.sheetsVersion != 0 {
		return
	}
	if r.sheetsVersion != r.Doc.Version || r.sheetsVersion == 0 {
		r.collectSheets()
		r.sheetsVersion = r.Doc.Version
	}
	r.cache = map[*dom.Node]*css.ComputedStyle{}
	r.pseudo = map[pseudoKey]*css.ComputedStyle{}
	r.version = r.Doc.Version
}

// StyleSheetNodes returns <style> and <link rel=stylesheet> elements in
// tree order (the engine uses it to know which links to fetch).
func StyleSheetNodes(doc *dom.Document) []*dom.Node {
	var out []*dom.Node
	doc.Walk(func(n *dom.Node) bool {
		if n.Type != dom.ElementNode {
			return true
		}
		if n.Namespace == dom.NamespaceHTML || n.Namespace == dom.NamespaceSVG {
			switch n.LocalName {
			case "style":
				out = append(out, n)
				return false
			case "link":
				if n.Namespace == dom.NamespaceHTML && IsStylesheetLink(n) {
					out = append(out, n)
				}
			case "template":
				return false
			}
		}
		return true
	})
	return out
}

// IsStylesheetLink reports whether n is <link rel=stylesheet> (not alternate).
func IsStylesheetLink(n *dom.Node) bool {
	rel, _ := n.GetAttribute("rel")
	hasSS, alt := false, false
	for _, t := range strings.Fields(strings.ToLower(rel)) {
		switch t {
		case "stylesheet":
			hasSS = true
		case "alternate":
			alt = true
		}
	}
	return hasSS && !alt
}

func (r *Resolver) collectSheets() {
	var sheets []*css.Stylesheet
	seen := map[*dom.Node]bool{}
	for _, n := range StyleSheetNodes(r.Doc) {
		seen[n] = true
		if n.LocalName == "link" {
			if s := r.linked[n]; s != nil && mediaAttrOK(n) {
				sheets = append(sheets, s)
			}
			continue
		}
		if t, ok := n.GetAttribute("type"); ok && t != "" && !strings.EqualFold(strings.TrimSpace(t), "text/css") {
			continue
		}
		text := n.TextContent()
		ent, ok := r.styleCache[n]
		if !ok || ent.text != text {
			ent = styleSheetEntry{text: text, sheet: css.ParseStylesheet(text, baseURL(r.Doc), css.OriginAuthor)}
			if m, ok := n.GetAttribute("media"); ok && strings.TrimSpace(m) != "" {
				ent.sheet.Media = css.ParseMediaQueryList(m)
			}
			r.styleCache[n] = ent
		}
		sheets = append(sheets, ent.sheet)
	}
	for n := range r.styleCache {
		if !seen[n] {
			delete(r.styleCache, n)
		}
	}
	sheets = append(sheets, r.extra...)
	r.Engine.SetSheets(sheets)
	r.Engine.SetQuirks(r.Doc.Mode == dom.Quirks)
}

// media on <link> is carried by the sheet itself (the engine sets Stylesheet.Media).
func mediaAttrOK(n *dom.Node) bool { return true }

func baseURL(d *dom.Document) string {
	if u := d.BaseURL(); u != nil {
		return u.String()
	}
	return ""
}

// Sheets returns the author sheets currently in effect.
func (r *Resolver) Sheets() []*css.Stylesheet {
	r.sync()
	var out []*css.Stylesheet
	for _, n := range StyleSheetNodes(r.Doc) {
		if n.LocalName == "link" {
			if s := r.linked[n]; s != nil {
				out = append(out, s)
			}
		} else if e, ok := r.styleCache[n]; ok {
			out = append(out, e.sheet)
		}
	}
	return append(out, r.extra...)
}

func (r *Resolver) inlineDecls(n *dom.Node) []css.Declaration {
	if n.Namespace != dom.NamespaceHTML && n.Namespace != dom.NamespaceSVG && n.Namespace != dom.NamespaceMathML {
		return nil
	}
	s, ok := n.GetAttribute("style")
	if !ok || s == "" {
		return nil
	}
	if d, ok := r.inline[s]; ok {
		return d
	}
	if len(r.inline) > 4096 {
		r.inline = map[string][]css.Declaration{}
	}
	d := css.ParseDeclarations(s)
	r.inline[s] = d
	return d
}

// Style returns the computed style of n. For text and other non-element
// nodes it returns the parent element's style. Returns nil for nodes not in
// a document tree with an element ancestor.
func (r *Resolver) Style(n *dom.Node) *css.ComputedStyle {
	r.sync()
	return r.style(n, 0)
}

func (r *Resolver) style(n *dom.Node, _ int) *css.ComputedStyle {
	if n == nil {
		return nil
	}
	if n.Type != dom.ElementNode {
		n = n.ParentElement()
		if n == nil {
			return nil
		}
	}
	if cs, ok := r.cache[n]; ok {
		return cs
	}
	// Walk up to the nearest cached ancestor (iteratively: DOMs built by
	// script can be arbitrarily deep), then compute top-down.
	chain := []*dom.Node{n}
	var parent *css.ComputedStyle
	for p := n.ParentElement(); p != nil; p = p.ParentElement() {
		if cs, ok := r.cache[p]; ok {
			parent = cs
			break
		}
		chain = append(chain, p)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		e := chain[i]
		cs := r.Engine.Compute(Element(e), r.inlineDecls(e), parent, css.PseudoNone)
		if r.Override != nil {
			if o := r.Override(e, cs); o != nil {
				cs = o
			}
		}
		r.cache[e] = cs
		parent = cs
	}
	return parent
}

// PseudoStyle returns the style of a pseudo-element of n (::before, ::after,
// ::marker, ::first-line, ::first-letter, ::placeholder, ::selection), or nil
// when no rules target it (for ::before/::after also when content is none).
func (r *Resolver) PseudoStyle(n *dom.Node, p css.PseudoElement) *css.ComputedStyle {
	r.sync()
	if n == nil || n.Type != dom.ElementNode {
		return nil
	}
	if p != css.PseudoMarker && !r.Engine.HasPseudoRules(p) {
		return nil
	}
	k := pseudoKey{n, p}
	if cs, ok := r.pseudo[k]; ok {
		return cs
	}
	base := r.style(n, 0)
	cs := r.Engine.Compute(Element(n), nil, base, p)
	r.pseudo[k] = cs
	return cs
}
