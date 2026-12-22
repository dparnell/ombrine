package dom

// Selection is a document's selection (the Selection API with at most one
// range, as in browsers other than Firefox). It is shared by the engine
// (mouse selection, painting, copy) and webapi (window.getSelection()).
// The range is a live Range, so it follows DOM mutations.
type Selection struct {
	doc      *Document
	r        *Range
	backward bool // the focus precedes the anchor
}

// Selection returns the document's selection object.
func (d *Document) Selection() *Selection {
	if d.selection == nil {
		d.selection = &Selection{doc: d}
	}
	return d.selection
}

// changed notifies Document.OnSelectionChange.
func (s *Selection) changed() {
	if f := s.doc.OnSelectionChange; f != nil {
		f()
	}
}

// Range returns the selection's range, or nil.
func (s *Selection) Range() *Range { return s.r }

// RangeCount returns 0 or 1.
func (s *Selection) RangeCount() int {
	if s.r == nil {
		return 0
	}
	return 1
}

// IsCollapsed reports whether the selection is empty or a caret.
func (s *Selection) IsCollapsed() bool { return s.r == nil || s.r.Collapsed() }

// Backward reports whether the focus precedes the anchor.
func (s *Selection) Backward() bool { return s.r != nil && s.backward }

// Anchor returns the anchor boundary point.
func (s *Selection) Anchor() (*Node, int) {
	if s.r == nil {
		return nil, 0
	}
	if s.backward {
		return s.r.endNode, s.r.endOffset
	}
	return s.r.startNode, s.r.startOffset
}

// Focus returns the focus boundary point.
func (s *Selection) Focus() (*Node, int) {
	if s.r == nil {
		return nil, 0
	}
	if s.backward {
		return s.r.startNode, s.r.startOffset
	}
	return s.r.endNode, s.r.endOffset
}

// inDoc reports whether n can hold a selection boundary of s.
func (s *Selection) inDoc(n *Node) bool {
	return n != nil && n.OwnerDocument == s.doc && n.Root() == &s.doc.Node
}

// SetBaseAndExtent selects from the anchor (an, ao) to the focus (fn, fo).
// Points outside the document are ignored (the selection is unchanged).
func (s *Selection) SetBaseAndExtent(an *Node, ao int, fn *Node, fo int) error {
	if an == nil || fn == nil {
		return newErr("TypeError", "null boundary point")
	}
	if err := checkBP(an, ao); err != nil {
		return err
	}
	if err := checkBP(fn, fo); err != nil {
		return err
	}
	if !s.inDoc(an) || !s.inDoc(fn) {
		return nil
	}
	r := s.doc.CreateRange()
	if compareBP(an, ao, fn, fo) <= 0 {
		r.setBoth(an, ao, fn, fo)
		s.backward = false
	} else {
		r.setBoth(fn, fo, an, ao)
		s.backward = true
	}
	s.r = r
	s.changed()
	return nil
}

// Collapse places a caret at (n, off); n == nil removes all ranges.
func (s *Selection) Collapse(n *Node, off int) error {
	if n == nil {
		s.RemoveAllRanges()
		return nil
	}
	return s.SetBaseAndExtent(n, off, n, off)
}

// Extend moves the focus to (n, off), keeping the anchor.
func (s *Selection) Extend(n *Node, off int) error {
	if s.r == nil {
		return newErr("InvalidStateError", "there is no selection to extend")
	}
	an, ao := s.Anchor()
	return s.SetBaseAndExtent(an, ao, n, off)
}

// AddRange sets the selection to r if it is empty (the range object is
// kept, so later changes to r change the selection).
func (s *Selection) AddRange(r *Range) {
	if s.r != nil || r == nil || !s.inDoc(r.startNode) {
		return
	}
	s.r, s.backward = r, false
	s.changed()
}

// RemoveRange removes r if it is the selection's range.
func (s *Selection) RemoveRange(r *Range) error {
	if r == nil || r != s.r {
		return newErr("NotFoundError", "the range is not in the selection")
	}
	s.RemoveAllRanges()
	return nil
}

// RemoveAllRanges empties the selection.
func (s *Selection) RemoveAllRanges() {
	if s.r == nil {
		return
	}
	s.r, s.backward = nil, false
	s.changed()
}

// SelectAllChildren selects the contents of n.
func (s *Selection) SelectAllChildren(n *Node) error {
	if n == nil || n.Type == DocumentTypeNode {
		return newErr("InvalidNodeTypeError", "invalid node")
	}
	return s.SetBaseAndExtent(n, 0, n, n.Length())
}

// ContainsNode reports whether n is (partially, if allowPartial) selected.
func (s *Selection) ContainsNode(n *Node, allowPartial bool) bool {
	if s.r == nil || n == nil || n.Root() != s.r.root() {
		return false
	}
	if allowPartial {
		return s.r.IntersectsNode(n)
	}
	p := n.Parent
	if p == nil {
		return false
	}
	i := n.Index()
	return compareBP(s.r.startNode, s.r.startOffset, p, i) <= 0 && compareBP(p, i+1, s.r.endNode, s.r.endOffset) <= 0
}

// String returns the selected text (Range stringification).
func (s *Selection) String() string {
	if s.r == nil {
		return ""
	}
	return s.r.String()
}

func (r *Range) setBoth(sn *Node, so int, en *Node, eo int) {
	r.setDoc(sn)
	r.startNode, r.startOffset = sn, so
	r.endNode, r.endOffset = en, eo
}
