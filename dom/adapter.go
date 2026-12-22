package dom

// ElementAdapter exposes an element through the method set of the
// css.Element interface (see ARCHITECTURE.md) without dom importing css.
//
// Go interfaces need identical method signatures, so the methods returning
// elements return *ElementAdapter (nil when absent) and State takes dom's
// ElementState. The css side wraps it in a tiny struct, e.g.
//
//	type domEl struct{ a *dom.ElementAdapter }
//	func (e domEl) Parent() css.Element { if p := e.a.Parent(); p != nil { return domEl{p} }; return nil }
//	func (e domEl) State(s css.ElementState) bool { return e.a.StateByName(s.String()) }
//
// A single-pointer struct converts to an interface without allocating, and
// adapters are cached per node, so matching does not allocate.
type ElementAdapter struct {
	n *Node
}

// Adapter returns the (cached) adapter for an element node; nil for nil or
// non-element nodes.
func (n *Node) Adapter() *ElementAdapter {
	if n == nil || n.Type != ElementNode {
		return nil
	}
	r := n.rareData()
	if r.adapter == nil {
		r.adapter = &ElementAdapter{n}
	}
	return r.adapter
}

// Node returns the underlying node.
func (a *ElementAdapter) Node() *Node { return a.n }

// LocalName returns the element's local name.
func (a *ElementAdapter) LocalName() string { return a.n.LocalName }

// Namespace returns the element's namespace URI.
func (a *ElementAdapter) Namespace() string { return a.n.Namespace }

// ID returns the id attribute.
func (a *ElementAdapter) ID() string { return a.n.ID() }

// HasClass reports class membership (quirks-mode aware).
func (a *ElementAdapter) HasClass(name string) bool { return a.n.HasClass(name) }

// Attr returns an attribute by qualified name; the name is ASCII-lowercased
// for HTML elements in HTML documents (case-insensitive matching), and is
// case-sensitive for foreign elements.
func (a *ElementAdapter) Attr(name string) (string, bool) { return a.n.GetAttribute(name) }

// AttrNS returns an attribute by namespace and local name ("*" matches any namespace).
func (a *ElementAdapter) AttrNS(ns, local string) (string, bool) {
	if ns == "*" {
		for _, at := range a.n.Attrs {
			if at.Name == local {
				return at.Value, true
			}
		}
		return "", false
	}
	return a.n.GetAttributeNS(ns, local)
}

// Parent returns the parent element, or nil at the root (also when the
// parent is a Document or DocumentFragment). For a child of a shadow root it
// returns the shadow host: selector matching treats the host as the
// (featureless) parent of the shadow tree's top-level elements.
func (a *ElementAdapter) Parent() *ElementAdapter {
	p := a.n.Parent
	if p == nil {
		return nil
	}
	if p.Type == ElementNode {
		return p.Adapter()
	}
	if sh := p.Shadow(); sh != nil {
		return sh.Host.Adapter()
	}
	return nil
}

// TreeScope returns the shadow root the element is in, or nil when it is in
// a document (or detached/fragment) tree.
func (a *ElementAdapter) TreeScope() *Node { return a.n.ContainingShadowRoot() }

// ScopeHost returns the host of the shadow tree the element is in (nil
// outside shadow trees).
func (a *ElementAdapter) ScopeHost() *ElementAdapter {
	if sr := a.n.ContainingShadowRoot(); sr != nil {
		return sr.rare.shadow.Host.Adapter()
	}
	return nil
}

// AssignedSlot returns the slot the element is assigned to (nil if none).
func (a *ElementAdapter) AssignedSlot() *ElementAdapter { return a.n.AssignedSlot().Adapter() }

// HasCustomState reports whether the element's custom state set contains name.
func (a *ElementAdapter) HasCustomState(name string) bool { return a.n.HasCustomState(name) }

// PrevElementSibling returns the previous sibling element.
func (a *ElementAdapter) PrevElementSibling() *ElementAdapter {
	return a.n.PreviousElementSibling().Adapter()
}

// NextElementSibling returns the next sibling element.
func (a *ElementAdapter) NextElementSibling() *ElementAdapter {
	return a.n.NextElementSibling().Adapter()
}

// FirstElementChild returns the first child element.
func (a *ElementAdapter) FirstElementChild() *ElementAdapter {
	return a.n.FirstElementChild().Adapter()
}

// LastElementChild returns the last child element.
func (a *ElementAdapter) LastElementChild() *ElementAdapter {
	return a.n.LastElementChild().Adapter()
}

// IsRoot reports whether the element is the document element.
func (a *ElementAdapter) IsRoot() bool {
	return a.n.Parent != nil && a.n.Parent.Type == DocumentNode
}

// IsEmpty implements :empty: no element children and no non-empty text.
func (a *ElementAdapter) IsEmpty() bool {
	for c := a.n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == ElementNode || (c.IsText() && c.Data != "") {
			return false
		}
	}
	return true
}

// State reports whether the element is in state s (stored flags such as
// hover/focus, or computed ones such as checked/disabled/link).
func (a *ElementAdapter) State(s ElementState) bool {
	return a.n.HasState(s)
}

// StateByName is State keyed by pseudo-class name ("hover", "checked", ...).
func (a *ElementAdapter) StateByName(name string) bool {
	s, ok := StateByName(name)
	return ok && a.State(s)
}

// Lang returns the element's language.
func (a *ElementAdapter) Lang() string { return a.n.Lang() }

// IsHTML reports whether the element is in the HTML namespace of an HTML
// document (attribute selectors are then case-insensitive for some names).
func (a *ElementAdapter) IsHTML() bool {
	return a.n.Namespace == NamespaceHTML && a.n.OwnerDocument != nil && a.n.OwnerDocument.IsHTML
}

// QuirksMode reports whether the element's document is in quirks mode.
func (a *ElementAdapter) QuirksMode() bool {
	return a.n.OwnerDocument != nil && a.n.OwnerDocument.Mode == Quirks
}

// Index returns the element's 1-based position among sibling elements
// (for :nth-child).
func (a *ElementAdapter) Index() int {
	i := 1
	for c := a.n.PreviousElementSibling(); c != nil; c = c.PreviousElementSibling() {
		i++
	}
	return i
}
