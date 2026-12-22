package webapi

import (
	"browser/dom"
	"browser/html"
	"browser/internal/geom"
	"browser/js"
)

func (w *Window) wrapRange(r *dom.Range) js.Value {
	return w.rt.NewHostObject(w.classes["Range"].JS, r).Value()
}

func (w *Window) installTraversal() {
	ar := w.DefineClass("AbstractRange", "", nil, 0)
	rh := func(c *Call) *dom.Range { return HostAs[*dom.Range](c) }
	ar.Getter("startContainer", func(c *Call) js.Value { return w.Wrap(rh(c).StartContainer()) })
	ar.Getter("startOffset", func(c *Call) js.Value { return Int(rh(c).StartOffset()) })
	ar.Getter("endContainer", func(c *Call) js.Value { return w.Wrap(rh(c).EndContainer()) })
	ar.Getter("endOffset", func(c *Call) js.Value { return Int(rh(c).EndOffset()) })
	ar.Getter("collapsed", func(c *Call) js.Value { return Bool(rh(c).Collapsed()) })
	r := w.DefineClass("Range", "AbstractRange", func(c *Call) js.Value {
		c.This.Object().SetHost(w.doc.CreateRange())
		return js.Undefined
	}, 0)
	r.Const("START_TO_START", 0).Const("START_TO_END", 1).Const("END_TO_END", 2).Const("END_TO_START", 3)
	r.Getter("commonAncestorContainer", func(c *Call) js.Value { return w.Wrap(rh(c).CommonAncestorContainer()) })
	r.Method("setStart", 2, func(c *Call) js.Value {
		c.Need(2)
		c.Check(rh(c).SetStart(c.NodeArg(0), int(c.ULong(1))))
		return js.Undefined
	})
	r.Method("setEnd", 2, func(c *Call) js.Value {
		c.Need(2)
		c.Check(rh(c).SetEnd(c.NodeArg(0), int(c.ULong(1))))
		return js.Undefined
	})
	r.Method("setStartBefore", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).SetStartBefore(c.NodeArg(0))); return js.Undefined })
	r.Method("setStartAfter", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).SetStartAfter(c.NodeArg(0))); return js.Undefined })
	r.Method("setEndBefore", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).SetEndBefore(c.NodeArg(0))); return js.Undefined })
	r.Method("setEndAfter", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).SetEndAfter(c.NodeArg(0))); return js.Undefined })
	r.Method("collapse", 0, func(c *Call) js.Value { rh(c).Collapse(c.Bool(0)); return js.Undefined })
	r.Method("selectNode", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).SelectNode(c.NodeArg(0))); return js.Undefined })
	r.Method("selectNodeContents", 1, func(c *Call) js.Value {
		c.Need(1)
		c.Check(rh(c).SelectNodeContents(c.NodeArg(0)))
		return js.Undefined
	})
	r.Method("compareBoundaryPoints", 2, func(c *Call) js.Value {
		c.Need(2)
		src, ok := ArgHost[*dom.Range](c, 1)
		if !ok {
			c.TypeError("parameter 2 is not of type 'Range'.")
		}
		how := int(c.Num(0))
		if how < 0 || how > 3 {
			c.DOMError("NotSupportedError", "The comparison method provided must be one of 'START_TO_START', 'START_TO_END', 'END_TO_END', or 'END_TO_START'.")
		}
		v, err := rh(c).CompareBoundaryPoints(how, src)
		c.Check(err)
		return Int(v)
	})
	r.Method("deleteContents", 0, func(c *Call) js.Value { c.Check(rh(c).DeleteContents()); return js.Undefined })
	r.Method("extractContents", 0, func(c *Call) js.Value {
		f, err := rh(c).ExtractContents()
		c.Check(err)
		return w.Wrap(f)
	})
	r.Method("cloneContents", 0, func(c *Call) js.Value {
		f, err := rh(c).CloneContents()
		c.Check(err)
		return w.Wrap(f)
	})
	r.Method("insertNode", 1, func(c *Call) js.Value { c.Need(1); c.Check(rh(c).InsertNode(c.NodeArg(0))); return js.Undefined })
	r.Method("surroundContents", 1, func(c *Call) js.Value {
		c.Need(1)
		c.Check(rh(c).SurroundContents(c.NodeArg(0)))
		return js.Undefined
	})
	r.Method("cloneRange", 0, func(c *Call) js.Value { return w.wrapRange(rh(c).CloneRange()) })
	r.Method("detach", 0, func(c *Call) js.Value { return js.Undefined })
	r.Method("isPointInRange", 2, func(c *Call) js.Value {
		c.Need(2)
		v, err := rh(c).IsPointInRange(c.NodeArg(0), int(c.ULong(1)))
		c.Check(err)
		return Bool(v)
	})
	r.Method("comparePoint", 2, func(c *Call) js.Value {
		c.Need(2)
		v, err := rh(c).ComparePoint(c.NodeArg(0), int(c.ULong(1)))
		c.Check(err)
		return Int(v)
	})
	r.Method("intersectsNode", 1, func(c *Call) js.Value { c.Need(1); return Bool(rh(c).IntersectsNode(c.NodeArg(0))) })
	r.Method("toString", 0, func(c *Call) js.Value { return Str(rh(c).String()) })
	r.Method("createContextualFragment", 1, func(c *Call) js.Value {
		c.Need(1)
		ctx := rh(c).StartContainer()
		if ctx.Type != dom.ElementNode {
			if p := ctx.ParentElement(); p != nil {
				ctx = p
			} else {
				ctx = nil
			}
		}
		if ctx == nil || (ctx.IsHTMLElement("html") && ctx.OwnerDocument.IsHTML) {
			ctx = w.doc.CreateElement("body")
		}
		nodes := html.ParseFragmentString(c.Str(0), ctx, html.ParseOptions{})
		f := ctx.OwnerDocument.CreateDocumentFragment()
		for _, n := range nodes {
			f.AppendChild(n)
		}
		// scripts in a contextual fragment are executable (not "already started")
		return w.Wrap(f)
	})
	rects := func(rg *dom.Range) []geom.Rect {
		var out []geom.Rect
		root := rg.CommonAncestorContainer()
		if root == nil {
			return nil
		}
		root.Walk(func(n *dom.Node) bool {
			if n.Type == dom.TextNode && rg.IntersectsNode(n) {
				out = append(out, w.clientRects(n)...)
				return false
			}
			return true
		})
		if len(out) == 0 {
			el := root
			if el.Type != dom.ElementNode {
				el = el.ParentElement()
			}
			if el != nil {
				if r, ok := w.clientRect(el); ok {
					out = append(out, r)
				}
			}
		}
		return out
	}
	r.Method("getClientRects", 0, func(c *Call) js.Value {
		var vals []js.Value
		for _, x := range rects(rh(c)) {
			vals = append(vals, w.newDOMRect(x, true))
		}
		return w.newRectList(vals)
	})
	r.Method("getBoundingClientRect", 0, func(c *Call) js.Value {
		rs := rects(rh(c))
		var u geom.Rect
		for i, x := range rs {
			if i == 0 {
				u = x
			} else {
				u = u.Union(x)
			}
		}
		return w.newDOMRect(u, true)
	})
	sr := w.DefineClass("StaticRange", "AbstractRange", func(c *Call) js.Value {
		rg := w.doc.CreateRange()
		if o := c.Obj(0); o != nil {
			sc := w.nodeOf(c.Get(o, "startContainer"))
			ec := w.nodeOf(c.Get(o, "endContainer"))
			if sc == nil || ec == nil {
				c.TypeError("startContainer and endContainer are required.")
			}
			rg.SetStart(sc, int(toUint32(w.toNum(c.Get(o, "startOffset")))))
			rg.SetEnd(ec, int(toUint32(w.toNum(c.Get(o, "endOffset")))))
		}
		c.This.Object().SetHost(rg)
		return js.Undefined
	}, 1)
	_ = sr

	// NodeFilter
	nf := w.rt.NewObject()
	for k, v := range map[string]float64{"FILTER_ACCEPT": 1, "FILTER_REJECT": 2, "FILTER_SKIP": 3,
		"SHOW_ALL": 0xFFFFFFFF, "SHOW_ELEMENT": 1, "SHOW_ATTRIBUTE": 2, "SHOW_TEXT": 4, "SHOW_CDATA_SECTION": 8,
		"SHOW_ENTITY_REFERENCE": 0x10, "SHOW_ENTITY": 0x20, "SHOW_PROCESSING_INSTRUCTION": 0x40, "SHOW_COMMENT": 0x80,
		"SHOW_DOCUMENT": 0x100, "SHOW_DOCUMENT_TYPE": 0x200, "SHOW_DOCUMENT_FRAGMENT": 0x400, "SHOW_NOTATION": 0x800} {
		nf.DefineDataProperty(k, Num(v), false, true, false)
	}
	w.global.DefineDataProperty("NodeFilter", nf.Value(), true, false, true)

	tw := w.DefineClass("TreeWalker", "", nil, 0)
	twh := func(c *Call) *treeWalkerHost { return HostAs[*treeWalkerHost](c) }
	tw.Getter("root", func(c *Call) js.Value { return w.Wrap(twh(c).tw.Root()) })
	tw.Getter("whatToShow", func(c *Call) js.Value { return Num(float64(twh(c).tw.WhatToShow())) })
	tw.Getter("filter", func(c *Call) js.Value { return twh(c).filter })
	tw.Prop("currentNode", func(c *Call) js.Value { return w.Wrap(twh(c).tw.Current) }, func(c *Call, v js.Value) {
		n := w.nodeOf(v)
		if n == nil {
			c.TypeError("The provided value is not of type 'Node'.")
		}
		twh(c).tw.Current = n
	})
	step := func(name string, f func(t *dom.TreeWalker) (*dom.Node, error)) {
		tw.Method(name, 0, func(c *Call) js.Value {
			n, err := f(twh(c).tw)
			c.Check(err)
			return w.Wrap(n)
		})
	}
	step("parentNode", (*dom.TreeWalker).ParentNode)
	step("firstChild", (*dom.TreeWalker).FirstChild)
	step("lastChild", (*dom.TreeWalker).LastChild)
	step("previousSibling", (*dom.TreeWalker).PreviousSibling)
	step("nextSibling", (*dom.TreeWalker).NextSibling)
	step("previousNode", (*dom.TreeWalker).PreviousNode)
	step("nextNode", (*dom.TreeWalker).NextNode)

	ni := w.DefineClass("NodeIterator", "", nil, 0)
	nih := func(c *Call) *nodeIteratorHost { return HostAs[*nodeIteratorHost](c) }
	ni.Getter("root", func(c *Call) js.Value { return w.Wrap(nih(c).it.Root()) })
	ni.Getter("whatToShow", func(c *Call) js.Value { return Num(float64(nih(c).it.WhatToShow())) })
	ni.Getter("filter", func(c *Call) js.Value { return nih(c).filter })
	ni.Getter("referenceNode", func(c *Call) js.Value { return w.Wrap(nih(c).it.Reference) })
	ni.Getter("pointerBeforeReferenceNode", func(c *Call) js.Value { return Bool(nih(c).it.PointerBeforeReference) })
	ni.Method("nextNode", 0, func(c *Call) js.Value {
		n, err := nih(c).it.NextNode()
		c.Check(err)
		return w.Wrap(n)
	})
	ni.Method("previousNode", 0, func(c *Call) js.Value {
		n, err := nih(c).it.PreviousNode()
		c.Check(err)
		return w.Wrap(n)
	})
	ni.Method("detach", 0, func(c *Call) js.Value { return js.Undefined })

	w.installSelection()
}

type treeWalkerHost struct {
	tw     *dom.TreeWalker
	filter js.Value
}

type nodeIteratorHost struct {
	it     *dom.NodeIterator
	filter js.Value
}

// nodeFilter converts a JS NodeFilter (function or {acceptNode}).
func (w *Window) nodeFilter(f js.Value) dom.NodeFilterFunc {
	if f.IsNullish() {
		return nil
	}
	active := false
	return func(n *dom.Node) (dom.FilterResult, error) {
		if active {
			return 0, w.toJSError(DOMErr("InvalidStateError", "The filter is already active."))
		}
		active = true
		defer func() { active = false }()
		fn, this := f, js.Undefined
		if !f.IsCallable() {
			m, err := f.Object().Get(w.rt, "acceptNode")
			if err != nil {
				return 0, err
			}
			if !m.IsCallable() {
				return 0, w.toJSError(TypeErr("NodeFilter has no acceptNode method"))
			}
			fn, this = m, f
		}
		v, err := w.rt.Call(fn, this, w.Wrap(n))
		if err != nil {
			return 0, err
		}
		num, err := w.rt.ToNumber(v)
		if err != nil {
			return 0, err
		}
		return dom.FilterResult(toUint32(num) & 0xFFFF), nil
	}
}

func (w *Window) traversalArgs(c *Call) (*dom.Node, uint32, js.Value) {
	root := c.NodeArg(0)
	what := uint32(0xFFFFFFFF)
	if c.Has(1) {
		what = c.ULong(1)
	}
	f := c.Arg(2)
	if !f.IsNullish() && !f.IsObject() {
		c.TypeError("parameter 3 is not of type 'NodeFilter'.")
	}
	return root, what, f
}

func (w *Window) newTreeWalker(c *Call, d *dom.Document) js.Value {
	root, what, f := w.traversalArgs(c)
	h := &treeWalkerHost{tw: d.CreateTreeWalker(root, what, w.nodeFilter(f)), filter: f}
	if f.IsUndefined() {
		h.filter = js.Null
	}
	return w.rt.NewHostObject(w.classes["TreeWalker"].JS, h).Value()
}

func (w *Window) newNodeIterator(c *Call, d *dom.Document) js.Value {
	root, what, f := w.traversalArgs(c)
	h := &nodeIteratorHost{it: d.CreateNodeIterator(root, what, w.nodeFilter(f)), filter: f}
	if f.IsUndefined() {
		h.filter = js.Null
	}
	return w.rt.NewHostObject(w.classes["NodeIterator"].JS, h).Value()
}

// ---------------------------------------------------------------------------
// Selection (minimal: a list of ranges, no rendering)

type selectionHost struct {
	ranges []*dom.Range
}

func (w *Window) getSelection() js.Value {
	if w.selectionObj == nil {
		w.selectionObj = w.rt.NewHostObject(w.classes["Selection"].JS, &selectionHost{})
	}
	return w.selectionObj.Value()
}

func (w *Window) installSelection() {
	s := w.DefineClass("Selection", "", nil, 0)
	sh := func(c *Call) *selectionHost { return HostAs[*selectionHost](c) }
	first := func(c *Call) *dom.Range {
		h := sh(c)
		if len(h.ranges) == 0 {
			return nil
		}
		return h.ranges[0]
	}
	s.Getter("rangeCount", func(c *Call) js.Value { return Int(len(sh(c).ranges)) })
	s.Getter("isCollapsed", func(c *Call) js.Value { r := first(c); return Bool(r == nil || r.Collapsed()) })
	s.Getter("type", func(c *Call) js.Value {
		r := first(c)
		switch {
		case r == nil:
			return Str("None")
		case r.Collapsed():
			return Str("Caret")
		}
		return Str("Range")
	})
	s.Getter("anchorNode", func(c *Call) js.Value {
		if r := first(c); r != nil {
			return w.Wrap(r.StartContainer())
		}
		return js.Null
	})
	s.Getter("anchorOffset", func(c *Call) js.Value {
		if r := first(c); r != nil {
			return Int(r.StartOffset())
		}
		return Int(0)
	})
	s.Getter("focusNode", func(c *Call) js.Value {
		if r := first(c); r != nil {
			return w.Wrap(r.EndContainer())
		}
		return js.Null
	})
	s.Getter("focusOffset", func(c *Call) js.Value {
		if r := first(c); r != nil {
			return Int(r.EndOffset())
		}
		return Int(0)
	})
	s.Method("getRangeAt", 1, func(c *Call) js.Value {
		h := sh(c)
		i := int(c.ULong(0))
		if i >= len(h.ranges) {
			c.DOMError("IndexSizeError", "The index provided is out of range.")
		}
		return w.wrapRange(h.ranges[i])
	})
	s.Method("addRange", 1, func(c *Call) js.Value {
		r, ok := ArgHost[*dom.Range](c, 0)
		if !ok {
			c.TypeError("parameter 1 is not of type 'Range'.")
		}
		h := sh(c)
		if len(h.ranges) == 0 {
			h.ranges = append(h.ranges, r)
		}
		return js.Undefined
	})
	s.Method("removeRange", 1, func(c *Call) js.Value {
		r, _ := ArgHost[*dom.Range](c, 0)
		h := sh(c)
		for i, x := range h.ranges {
			if x == r {
				h.ranges = append(h.ranges[:i], h.ranges[i+1:]...)
				break
			}
		}
		return js.Undefined
	})
	clear := func(c *Call) js.Value { sh(c).ranges = nil; return js.Undefined }
	s.Method("removeAllRanges", 0, clear)
	s.Method("empty", 0, clear)
	s.Method("collapse", 1, func(c *Call) js.Value {
		n := c.NullableNode(0)
		h := sh(c)
		if n == nil {
			h.ranges = nil
			return js.Undefined
		}
		r := n.OwnerDocument.CreateRange()
		c.Check(r.SetStart(n, int(c.ULong(1))))
		r.Collapse(true)
		h.ranges = []*dom.Range{r}
		return js.Undefined
	})
	s.Method("selectAllChildren", 1, func(c *Call) js.Value {
		n := c.NodeArg(0)
		r := n.OwnerDocument.CreateRange()
		c.Check(r.SelectNodeContents(n))
		sh(c).ranges = []*dom.Range{r}
		return js.Undefined
	})
	s.Method("setBaseAndExtent", 4, func(c *Call) js.Value {
		a, f := c.NodeArg(0), c.NodeArg(2)
		r := a.OwnerDocument.CreateRange()
		c.Check(r.SetStart(a, int(c.ULong(1))))
		c.Check(r.SetEnd(f, int(c.ULong(3))))
		sh(c).ranges = []*dom.Range{r}
		return js.Undefined
	})
	s.Method("containsNode", 1, func(c *Call) js.Value {
		r := first(c)
		return Bool(r != nil && r.IntersectsNode(c.NodeArg(0)))
	})
	s.Method("deleteFromDocument", 0, func(c *Call) js.Value {
		if r := first(c); r != nil {
			c.Check(r.DeleteContents())
		}
		return js.Undefined
	})
	s.Method("toString", 0, func(c *Call) js.Value {
		if r := first(c); r != nil {
			return Str(r.String())
		}
		return Str("")
	})
	s.Method("extend", 1, func(c *Call) js.Value { return js.Undefined })
	s.Method("modify", 0, func(c *Call) js.Value { return js.Undefined })
}
