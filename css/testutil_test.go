package css

import (
	"strings"
	"testing"
)

// tElem is a minimal Element implementation for tests.
type tElem struct {
	tag    string
	ns     string
	attrs  map[string]string
	kids   []*tElem
	parent *tElem
	states map[ElementState]bool
	text   bool // has text content (affects :empty)
}

// E builds an HTML element. attrs is "k=v k2=v2" (values may not contain
// spaces except class, which uses '.' separators: class=a.b).
func E(tag, attrs string, kids ...*tElem) *tElem {
	e := &tElem{tag: tag, ns: NamespaceHTML, attrs: map[string]string{}, states: map[ElementState]bool{}}
	for _, kv := range strings.Fields(attrs) {
		k, v, _ := strings.Cut(kv, "=")
		if k == "class" {
			v = strings.ReplaceAll(v, ".", " ")
		}
		e.attrs[k] = v
	}
	for _, k := range kids {
		k.parent = e
		e.kids = append(e.kids, k)
	}
	return e
}

func SVG(tag, attrs string, kids ...*tElem) *tElem {
	e := E(tag, attrs, kids...)
	e.ns = NamespaceSVG
	return e
}

func (e *tElem) LocalName() string { return e.tag }
func (e *tElem) Namespace() string { return e.ns }
func (e *tElem) ID() string        { return e.attrs["id"] }
func (e *tElem) HasClass(n string) bool {
	for _, c := range strings.Fields(e.attrs["class"]) {
		if c == n {
			return true
		}
	}
	return false
}
func (e *tElem) Attr(n string) (string, bool) { v, ok := e.attrs[n]; return v, ok }
func (e *tElem) Parent() Element {
	if e.parent == nil {
		return nil
	}
	return e.parent
}
func (e *tElem) sib(d int) Element {
	if e.parent == nil {
		return nil
	}
	for i, k := range e.parent.kids {
		if k == e {
			j := i + d
			if j >= 0 && j < len(e.parent.kids) {
				return e.parent.kids[j]
			}
			return nil
		}
	}
	return nil
}
func (e *tElem) PrevElementSibling() Element { return e.sib(-1) }
func (e *tElem) NextElementSibling() Element { return e.sib(1) }
func (e *tElem) FirstElementChild() Element {
	if len(e.kids) == 0 {
		return nil
	}
	return e.kids[0]
}
func (e *tElem) LastElementChild() Element {
	if len(e.kids) == 0 {
		return nil
	}
	return e.kids[len(e.kids)-1]
}
func (e *tElem) IsRoot() bool              { return e.parent == nil }
func (e *tElem) IsEmpty() bool             { return len(e.kids) == 0 && !e.text }
func (e *tElem) State(s ElementState) bool { return e.states[s] }
func (e *tElem) Lang() string {
	for x := e; x != nil; x = x.parent {
		if l, ok := x.attrs["lang"]; ok {
			return l
		}
	}
	return ""
}

// find returns the first element (pre-order) with the given id.
func (e *tElem) find(id string) *tElem {
	if e.attrs["id"] == id {
		return e
	}
	for _, k := range e.kids {
		if f := k.find(id); f != nil {
			return f
		}
	}
	return nil
}

// computeAll computes styles for el and its ancestors (root first).
func computeChain(eng *Engine, el *tElem) *ComputedStyle {
	var chain []*tElem
	for x := el; x != nil; x = x.parent {
		chain = append([]*tElem{x}, chain...)
	}
	var cs *ComputedStyle
	for _, x := range chain {
		var inline []Declaration
		if s, ok := x.attrs["style"]; ok {
			inline = ParseDeclarations(strings.ReplaceAll(s, "_", " "))
		}
		cs = eng.Compute(x, inline, cs, PseudoNone)
	}
	return cs
}

// styleOf builds an engine with the UA sheet plus css and returns the
// computed style of the element with the given id.
func styleOf(t *testing.T, css string, root *tElem, id string) *ComputedStyle {
	t.Helper()
	eng := NewEngine(DefaultUAStylesheet())
	eng.SetSheets([]*Stylesheet{ParseStylesheet(css, "http://example.com/dir/page.css", OriginAuthor)})
	el := root.find(id)
	if el == nil {
		t.Fatalf("no element #%s", id)
	}
	return computeChain(eng, el)
}
