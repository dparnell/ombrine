package dom

import "weak"

// NodeFilter whatToShow bits.
const (
	ShowAll                   uint32 = 0xFFFFFFFF
	ShowElement               uint32 = 0x1
	ShowAttribute             uint32 = 0x2
	ShowText                  uint32 = 0x4
	ShowCDATASection          uint32 = 0x8
	ShowProcessingInstruction uint32 = 0x40
	ShowComment               uint32 = 0x80
	ShowDocument              uint32 = 0x100
	ShowDocumentType          uint32 = 0x200
	ShowDocumentFragment      uint32 = 0x400
)

// FilterResult is a NodeFilter result.
type FilterResult int

const (
	FilterAccept FilterResult = 1
	FilterReject FilterResult = 2
	FilterSkip   FilterResult = 3
)

// NodeFilterFunc is a NodeFilter callback; a non-nil error (a JS exception)
// aborts the traversal and is propagated.
type NodeFilterFunc func(n *Node) (FilterResult, error)

type traverser struct {
	root       *Node
	whatToShow uint32
	filterFn   NodeFilterFunc
	active     bool
}

func (t *traverser) filter(n *Node) (FilterResult, error) {
	if t.active {
		return 0, newErr("InvalidStateError", "filter is already running")
	}
	bit := uint(n.Type) - 1
	if bit >= 32 || t.whatToShow&(1<<bit) == 0 {
		return FilterSkip, nil
	}
	if t.filterFn == nil {
		return FilterAccept, nil
	}
	t.active = true
	res, err := t.filterFn(n)
	t.active = false
	return res, err
}

// Root returns the traversal root.
func (t *traverser) Root() *Node { return t.root }

// WhatToShow returns the whatToShow mask.
func (t *traverser) WhatToShow() uint32 { return t.whatToShow }

// Filter returns the filter callback.
func (t *traverser) Filter() NodeFilterFunc { return t.filterFn }

// ---------------------------------------------------------------------------
// TreeWalker

// TreeWalker implements the DOM TreeWalker.
type TreeWalker struct {
	traverser
	Current *Node
}

// CreateTreeWalker implements document.createTreeWalker.
func (d *Document) CreateTreeWalker(root *Node, whatToShow uint32, filter NodeFilterFunc) *TreeWalker {
	return &TreeWalker{traverser{root: root, whatToShow: whatToShow, filterFn: filter}, root}
}

// ParentNode implements TreeWalker.parentNode.
func (w *TreeWalker) ParentNode() (*Node, error) {
	n := w.Current
	for n != nil && n != w.root {
		n = n.Parent
		if n != nil {
			res, err := w.filter(n)
			if err != nil {
				return nil, err
			}
			if res == FilterAccept {
				w.Current = n
				return n, nil
			}
		}
	}
	return nil, nil
}

func (w *TreeWalker) traverseChildren(first bool) (*Node, error) {
	var n *Node
	if first {
		n = w.Current.FirstChild
	} else {
		n = w.Current.LastChild
	}
	for n != nil {
		res, err := w.filter(n)
		if err != nil {
			return nil, err
		}
		if res == FilterAccept {
			w.Current = n
			return n, nil
		}
		if res == FilterSkip {
			var child *Node
			if first {
				child = n.FirstChild
			} else {
				child = n.LastChild
			}
			if child != nil {
				n = child
				continue
			}
		}
		for n != nil {
			var sib *Node
			if first {
				sib = n.NextSibling
			} else {
				sib = n.PrevSibling
			}
			if sib != nil {
				n = sib
				break
			}
			p := n.Parent
			if p == nil || p == w.root || p == w.Current {
				return nil, nil
			}
			n = p
		}
	}
	return nil, nil
}

// FirstChild implements TreeWalker.firstChild.
func (w *TreeWalker) FirstChild() (*Node, error) { return w.traverseChildren(true) }

// LastChild implements TreeWalker.lastChild.
func (w *TreeWalker) LastChild() (*Node, error) { return w.traverseChildren(false) }

func (w *TreeWalker) traverseSiblings(next bool) (*Node, error) {
	n := w.Current
	if n == w.root {
		return nil, nil
	}
	for {
		var sib *Node
		if next {
			sib = n.NextSibling
		} else {
			sib = n.PrevSibling
		}
		for sib != nil {
			n = sib
			res, err := w.filter(n)
			if err != nil {
				return nil, err
			}
			if res == FilterAccept {
				w.Current = n
				return n, nil
			}
			if next {
				sib = n.FirstChild
			} else {
				sib = n.LastChild
			}
			if res == FilterReject || sib == nil {
				if next {
					sib = n.NextSibling
				} else {
					sib = n.PrevSibling
				}
			}
		}
		n = n.Parent
		if n == nil || n == w.root {
			return nil, nil
		}
		res, err := w.filter(n)
		if err != nil {
			return nil, err
		}
		if res == FilterAccept {
			return nil, nil
		}
	}
}

// NextSibling implements TreeWalker.nextSibling.
func (w *TreeWalker) NextSibling() (*Node, error) { return w.traverseSiblings(true) }

// PreviousSibling implements TreeWalker.previousSibling.
func (w *TreeWalker) PreviousSibling() (*Node, error) { return w.traverseSiblings(false) }

// PreviousNode implements TreeWalker.previousNode.
func (w *TreeWalker) PreviousNode() (*Node, error) {
	n := w.Current
	for n != w.root {
		sib := n.PrevSibling
		for sib != nil {
			n = sib
			res, err := w.filter(n)
			if err != nil {
				return nil, err
			}
			for res != FilterReject && n.LastChild != nil {
				n = n.LastChild
				res, err = w.filter(n)
				if err != nil {
					return nil, err
				}
			}
			if res == FilterAccept {
				w.Current = n
				return n, nil
			}
			sib = n.PrevSibling
		}
		if n == w.root || n.Parent == nil {
			return nil, nil
		}
		n = n.Parent
		res, err := w.filter(n)
		if err != nil {
			return nil, err
		}
		if res == FilterAccept {
			w.Current = n
			return n, nil
		}
	}
	return nil, nil
}

// NextNode implements TreeWalker.nextNode.
func (w *TreeWalker) NextNode() (*Node, error) {
	n := w.Current
	res := FilterAccept
	for {
		for res != FilterReject && n.FirstChild != nil {
			n = n.FirstChild
			var err error
			res, err = w.filter(n)
			if err != nil {
				return nil, err
			}
			if res == FilterAccept {
				w.Current = n
				return n, nil
			}
		}
		var sib *Node
		for tmp := n; tmp != nil; tmp = tmp.Parent {
			if tmp == w.root {
				return nil, nil
			}
			if tmp.NextSibling != nil {
				sib = tmp.NextSibling
				break
			}
		}
		if sib == nil {
			return nil, nil
		}
		n = sib
		var err error
		res, err = w.filter(n)
		if err != nil {
			return nil, err
		}
		if res == FilterAccept {
			w.Current = n
			return n, nil
		}
	}
}

// ---------------------------------------------------------------------------
// NodeIterator

// NodeIterator implements the DOM NodeIterator.
type NodeIterator struct {
	traverser
	Reference              *Node
	PointerBeforeReference bool
}

// CreateNodeIterator implements document.createNodeIterator.
func (d *Document) CreateNodeIterator(root *Node, whatToShow uint32, filter NodeFilterFunc) *NodeIterator {
	it := &NodeIterator{traverser{root: root, whatToShow: whatToShow, filterFn: filter}, root, true}
	live := d.iterators[:0]
	for _, w := range d.iterators {
		if w.Value() != nil {
			live = append(live, w)
		}
	}
	for i := len(live); i < len(d.iterators); i++ {
		d.iterators[i] = weak.Pointer[NodeIterator]{}
	}
	d.iterators = append(live, weak.Make(it))
	return it
}

func (it *NodeIterator) traverse(next bool) (*Node, error) {
	node := it.Reference
	before := it.PointerBeforeReference
	for {
		if next {
			if !before {
				n := node.NextInTree(it.root)
				if n == nil {
					return nil, nil
				}
				node = n
			} else {
				before = false
			}
		} else {
			if before {
				if node == it.root {
					return nil, nil
				}
				node = node.PrevInTree(it.root)
				if node == nil {
					return nil, nil
				}
			} else {
				before = true
			}
		}
		res, err := it.filter(node)
		if err != nil {
			return nil, err
		}
		if res == FilterAccept {
			break
		}
	}
	it.Reference = node
	it.PointerBeforeReference = before
	return node, nil
}

// NextNode implements NodeIterator.nextNode.
func (it *NodeIterator) NextNode() (*Node, error) { return it.traverse(true) }

// PreviousNode implements NodeIterator.previousNode.
func (it *NodeIterator) PreviousNode() (*Node, error) { return it.traverse(false) }

// Detach is a no-op (legacy).
func (it *NodeIterator) Detach() {}

func (d *Document) iteratorsPreRemove(toBeRemoved *Node) {
	for _, w := range d.iterators {
		it := w.Value()
		if it == nil {
			continue
		}
		if !toBeRemoved.IsInclusiveAncestorOf(it.Reference) || toBeRemoved == it.root {
			continue
		}
		if it.PointerBeforeReference {
			// next node following toBeRemoved that is not its descendant
			next := toBeRemoved.NextSkippingChildren(it.root)
			if next != nil && it.root.IsInclusiveAncestorOf(next) {
				it.Reference = next
				continue
			}
			it.PointerBeforeReference = false
		}
		if toBeRemoved.PrevSibling == nil {
			it.Reference = toBeRemoved.Parent
		} else {
			p := toBeRemoved.PrevSibling
			for p.LastChild != nil {
				p = p.LastChild
			}
			it.Reference = p
		}
	}
}
