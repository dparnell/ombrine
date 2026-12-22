package dom

import "reflect"

// compareDocumentPosition bits.
const (
	DocumentPositionDisconnected           = 0x01
	DocumentPositionPreceding              = 0x02
	DocumentPositionFollowing              = 0x04
	DocumentPositionContains               = 0x08
	DocumentPositionContainedBy            = 0x10
	DocumentPositionImplementationSpecific = 0x20
)

func ancestorsInclusive(n *Node) []*Node {
	var out []*Node
	for x := n; x != nil; x = x.Parent {
		out = append(out, x)
	}
	return out
}

// CompareDocumentPosition implements Node.compareDocumentPosition(other).
func (n *Node) CompareDocumentPosition(other *Node) int {
	if n == other {
		return 0
	}
	a := ancestorsInclusive(n)
	b := ancestorsInclusive(other)
	if a[len(a)-1] != b[len(b)-1] {
		r := DocumentPositionDisconnected | DocumentPositionImplementationSpecific
		if reflect.ValueOf(n).Pointer() < reflect.ValueOf(other).Pointer() {
			return r | DocumentPositionFollowing
		}
		return r | DocumentPositionPreceding
	}
	// walk down from the root while the chains agree
	i, j := len(a)-1, len(b)-1
	for i >= 0 && j >= 0 && a[i] == b[j] {
		i--
		j--
	}
	if i < 0 {
		// n is an ancestor of other
		return DocumentPositionContainedBy | DocumentPositionFollowing
	}
	if j < 0 {
		return DocumentPositionContains | DocumentPositionPreceding
	}
	// a[i] and b[j] are siblings
	for x := a[i].NextSibling; x != nil; x = x.NextSibling {
		if x == b[j] {
			return DocumentPositionFollowing
		}
	}
	return DocumentPositionPreceding
}

// Precedes reports whether n is before other in tree order (same tree).
func (n *Node) Precedes(other *Node) bool {
	return n.CompareDocumentPosition(other)&DocumentPositionFollowing != 0 &&
		n.CompareDocumentPosition(other)&DocumentPositionDisconnected == 0
}

func shallowEqual(a, b *Node) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case DocumentTypeNode:
		return a.Name == b.Name && a.PublicID == b.PublicID && a.SystemID == b.SystemID
	case ElementNode:
		if a.Namespace != b.Namespace || a.Prefix != b.Prefix || a.LocalName != b.LocalName ||
			len(a.Attrs) != len(b.Attrs) {
			return false
		}
		for _, x := range a.Attrs {
			found := false
			for _, y := range b.Attrs {
				if x.Namespace == y.Namespace && x.Name == y.Name && x.Value == y.Value {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	case ProcessingInstructionNode:
		return a.Target == b.Target && a.Data == b.Data
	case TextNode, CDATASectionNode, CommentNode:
		return a.Data == b.Data
	}
	return true
}

// IsEqualNode implements Node.isEqualNode (iterative).
func (n *Node) IsEqualNode(other *Node) bool {
	if other == nil {
		return false
	}
	x, y := n, other
	for {
		if !shallowEqual(x, y) || x.ChildCount() != y.ChildCount() {
			return false
		}
		if x.FirstChild != nil {
			x, y = x.FirstChild, y.FirstChild
			continue
		}
		for x != n && x.NextSibling == nil {
			x, y = x.Parent, y.Parent
		}
		if x == n {
			return true
		}
		x, y = x.NextSibling, y.NextSibling
	}
}

// IsSameNode implements Node.isSameNode.
func (n *Node) IsSameNode(other *Node) bool { return n == other }

// LookupNamespaceURI implements Node.lookupNamespaceURI. prefix "" means
// null; ok=false means the result is null.
func (n *Node) LookupNamespaceURI(prefix string) (string, bool) {
	return n.locateNamespace(prefix)
}

func (n *Node) locateNamespace(prefix string) (string, bool) {
	switch n.Type {
	case ElementNode:
		for el := n; el != nil; el = el.ParentElement() {
			if prefix == "xml" {
				return NamespaceXML, true
			}
			if prefix == "xmlns" {
				return NamespaceXMLNS, true
			}
			if el.Namespace != "" && el.Prefix == prefix {
				return el.Namespace, true
			}
			for _, a := range el.Attrs {
				if a.Namespace != NamespaceXMLNS {
					continue
				}
				if (a.Prefix == "xmlns" && a.Name == prefix && prefix != "") ||
					(prefix == "" && a.Prefix == "" && a.Name == "xmlns") {
					if a.Value == "" {
						return "", false
					}
					return a.Value, true
				}
			}
		}
		return "", false
	case DocumentNode:
		de := n.OwnerDocument.DocumentElement()
		if de == nil {
			return "", false
		}
		return de.locateNamespace(prefix)
	case DocumentTypeNode, DocumentFragmentNode:
		return "", false
	default:
		if p := n.ParentElement(); p != nil {
			return p.locateNamespace(prefix)
		}
		return "", false
	}
}

// LookupPrefix implements Node.lookupPrefix (ok=false means null).
func (n *Node) LookupPrefix(ns string) (string, bool) {
	if ns == "" {
		return "", false
	}
	var el *Node
	switch n.Type {
	case ElementNode:
		el = n
	case DocumentNode:
		el = n.OwnerDocument.DocumentElement()
	case DocumentTypeNode, DocumentFragmentNode:
		return "", false
	default:
		el = n.ParentElement()
	}
	for ; el != nil; el = el.ParentElement() {
		if el.Namespace == ns && el.Prefix != "" {
			return el.Prefix, true
		}
		for _, a := range el.Attrs {
			if a.Prefix == "xmlns" && a.Namespace == NamespaceXMLNS && a.Value == ns {
				return a.Name, true
			}
		}
	}
	return "", false
}

// IsDefaultNamespace implements Node.isDefaultNamespace.
func (n *Node) IsDefaultNamespace(ns string) bool {
	d, _ := n.locateNamespace("")
	return d == ns
}
