package dom_test

import (
	"strings"
	"testing"

	"browser/dom"
	"browser/html"
)

func attach(t *testing.T, host *dom.Node, mode dom.ShadowRootMode, inner string) *dom.Node {
	t.Helper()
	sr, err := host.AttachShadow(dom.ShadowRootInit{Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	if err := html.SetInnerHTML(sr, inner); err != nil {
		t.Fatal(err)
	}
	return sr
}

func label(t dom.EventTarget) string {
	n, ok := t.(*dom.Node)
	if !ok || n == nil {
		return "?"
	}
	if n.IsShadowRoot() {
		return "#shadow(" + n.ShadowHost().ID() + ")"
	}
	if n.Type == dom.DocumentNode {
		return "#document"
	}
	if id := n.ID(); id != "" {
		return id
	}
	return n.NodeName()
}

func labels(ts []dom.EventTarget) string {
	var s []string
	for _, t := range ts {
		s = append(s, label(t))
	}
	return strings.Join(s, ",")
}

func TestAttachShadowValidity(t *testing.T) {
	doc := parse(`<div id=d></div><a id=a></a><x-y id=x></x-y><span id=s></span>`)
	if _, err := doc.GetElementByID("a").AttachShadow(dom.ShadowRootInit{}); dom.ExceptionName(err) != "NotSupportedError" {
		t.Errorf("attachShadow on <a>: %v", err)
	}
	d := doc.GetElementByID("d")
	sr, err := d.AttachShadow(dom.ShadowRootInit{Mode: dom.ShadowClosed})
	if err != nil || d.ShadowRoot() != sr || sr.ShadowHost() != d || !sr.IsShadowRoot() {
		t.Fatalf("attachShadow on div: %v", err)
	}
	if _, err := d.AttachShadow(dom.ShadowRootInit{}); dom.ExceptionName(err) != "NotSupportedError" {
		t.Errorf("second attachShadow: %v", err)
	}
	if _, err := doc.GetElementByID("x").AttachShadow(dom.ShadowRootInit{}); err != nil {
		t.Errorf("custom element host: %v", err)
	}
	// shadow roots are not children and do not show up in tree walks
	if d.FirstChild != nil {
		t.Error("shadow root became a child")
	}
	in := doc.CreateElement("p")
	sr.AppendChild(in)
	if !in.IsConnected() || in.Root() != sr || in.GetRootNode(true) != &doc.Node {
		t.Error("connected / getRootNode")
	}
	if _, err := sr.CloneNode(true); dom.ExceptionName(err) != "NotSupportedError" {
		t.Error("cloning a shadow root must throw")
	}
	if _, err := doc.ImportNode(sr, true); dom.ExceptionName(err) != "NotSupportedError" {
		t.Error("importing a shadow root must throw")
	}
	// host-including ancestor check: a host cannot be inserted into its shadow tree
	if err := in.AppendChild(d); dom.ExceptionName(err) != "HierarchyRequestError" {
		t.Errorf("inserting host into its own shadow tree: %v", err)
	}
}

func TestSlotAssignmentNamed(t *testing.T) {
	doc := parse(`<div id=host><span id=a slot=one>a</span><span id=b>b</span>text</div>`)
	host := doc.GetElementByID("host")
	sr := attach(t, host, dom.ShadowOpen, `<slot id=s1 name=one></slot><slot id=def><i id=fb>fallback</i></slot><slot id=dup name=one></slot>`)
	s1, def, dup := sr.GetElementByID("s1"), sr.GetElementByID("def"), sr.GetElementByID("dup")
	a, b := doc.GetElementByID("a"), doc.GetElementByID("b")
	if got := names(s1.AssignedNodes()); got != "SPAN" || a.AssignedSlot() != s1 {
		t.Errorf("s1 assigned = %s", got)
	}
	if got := names(def.AssignedNodes()); got != "SPAN,#text" {
		t.Errorf("default slot = %s", got)
	}
	if len(dup.AssignedNodes()) != 0 {
		t.Error("only the first slot with a name gets nodes")
	}
	// flat tree: host -> shadow children; slot -> assigned nodes
	if got := names(dom.FlatTreeChildList(host)); got != "SLOT,SLOT,SLOT" {
		t.Errorf("flat children of host = %s", got)
	}
	if got := names(dom.FlatTreeChildList(def)); got != "SPAN,#text" {
		t.Errorf("flat children of default slot = %s", got)
	}
	if got := names(dom.FlatTreeChildList(dup)); got != "" {
		t.Errorf("empty slot without fallback = %q", got)
	}
	// changing the slot attribute reassigns
	b.SetAttribute("slot", "one")
	if got := names(s1.AssignedNodes()); got != "SPAN,SPAN" || b.AssignedSlot() != s1 {
		t.Errorf("after slot attr change s1 = %s", got)
	}
	// removing s1 moves the nodes to the next slot named "one"
	s1.Remove()
	if got := names(dup.AssignedNodes()); got != "SPAN,SPAN" {
		t.Errorf("after removing s1, dup = %s", got)
	}
	if len(s1.AssignedNodes()) != 0 {
		t.Error("removed slot keeps assigned nodes")
	}
	// fallback content when nothing is assigned
	b.Remove()
	a.Remove()
	host.LastChild.Remove()
	if got := names(dom.FlatTreeChildList(def)); got != "I" {
		t.Errorf("fallback = %s", got)
	}
	if a.AssignedSlot() != nil {
		t.Error("removed node keeps its slot")
	}
	// flattened assignment through a nested slot
	inner := sr.GetElementByID("fb")
	_ = inner
	host.AppendChild(doc.CreateTextNode("t2"))
	if got := names(def.FlattenedAssignedNodes()); got != "#text" {
		t.Errorf("flattened = %s", got)
	}
}

func TestSlotAssignmentManual(t *testing.T) {
	doc := parse(`<div id=host><b id=x>x</b><b id=y>y</b></div>`)
	host := doc.GetElementByID("host")
	sr, _ := host.AttachShadow(dom.ShadowRootInit{SlotAssignment: dom.SlotManual})
	html.SetInnerHTML(sr, `<slot id=s></slot><slot id=t></slot>`)
	s, tt := sr.GetElementByID("s"), sr.GetElementByID("t")
	x, y := doc.GetElementByID("x"), doc.GetElementByID("y")
	if len(s.AssignedNodes()) != 0 {
		t.Error("manual mode must not auto-assign")
	}
	s.AssignSlot([]*dom.Node{y, x})
	if got := labels(asTargets(s.AssignedNodes())); got != "y,x" {
		t.Errorf("manual assigned = %s (order of assign())", got)
	}
	tt.AssignSlot([]*dom.Node{x})
	if got := labels(asTargets(s.AssignedNodes())); got != "y" {
		t.Errorf("x must move to t: %s", got)
	}
	if x.AssignedSlot() != tt {
		t.Error("x assigned slot")
	}
}

func asTargets(ns []*dom.Node) []dom.EventTarget {
	out := make([]dom.EventTarget, len(ns))
	for i, n := range ns {
		out[i] = n
	}
	return out
}

func TestSlotChangeSignals(t *testing.T) {
	doc := parse(`<div id=host></div>`)
	host := doc.GetElementByID("host")
	calls := 0
	doc.OnSlotChange = func() { calls++ }
	sr := attach(t, host, dom.ShadowOpen, `<slot id=s></slot>`)
	doc.TakeSignalSlots()
	calls = 0
	host.AppendChild(doc.CreateElement("p"))
	host.AppendChild(doc.CreateElement("p"))
	sl := doc.TakeSignalSlots()
	if len(sl) != 1 || sl[0] != sr.GetElementByID("s") || calls != 1 {
		t.Errorf("signal slots = %d (calls %d)", len(sl), calls)
	}
	// no change -> no signal
	host.FirstChild.SetAttribute("title", "x")
	if len(doc.TakeSignalSlots()) != 0 {
		t.Error("unrelated mutation signaled a slot change")
	}
}

func TestEventRetargetingAndComposedPath(t *testing.T) {
	doc := parse(`<div id=outer><div id=host></div></div>`)
	host := doc.GetElementByID("host")
	sr := attach(t, host, dom.ShadowOpen, `<div id=wrap><button id=btn>b</button></div>`)
	btn := sr.GetElementByID("btn")

	type seen struct{ cur, target, path string }
	var log []seen
	listen := func(n dom.EventTarget, typ string) {
		n.Listeners().Add(&dom.Listener{Type: typ, Callback: new(int)})
	}
	invoke := func(l *dom.Listener, ev *dom.Event) {
		log = append(log, seen{label(ev.CurrentTarget), label(ev.Target), labels(ev.ComposedPath())})
	}
	for _, n := range []dom.EventTarget{btn, sr, host, doc.GetElementByID("outer"), &doc.Node} {
		listen(n, "x")
	}

	// composed event: crosses the shadow boundary, target retargeted to host
	ev := dom.NewEvent("x", true, false)
	ev.Composed = true
	dom.Dispatch(btn, ev, invoke)
	want := []seen{
		{"btn", "btn", "btn,wrap,#shadow(host),host,outer,BODY,HTML,#document"},
		{"#shadow(host)", "btn", "btn,wrap,#shadow(host),host,outer,BODY,HTML,#document"},
		{"host", "host", "btn,wrap,#shadow(host),host,outer,BODY,HTML,#document"},
		{"outer", "host", "btn,wrap,#shadow(host),host,outer,BODY,HTML,#document"},
		{"#document", "host", "btn,wrap,#shadow(host),host,outer,BODY,HTML,#document"},
	}
	if len(log) != len(want) {
		t.Fatalf("composed: got %v", log)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Errorf("composed[%d] = %+v, want %+v", i, log[i], want[i])
		}
	}
	if ev.Target != host {
		t.Errorf("after dispatch target = %s, want host (not in a shadow tree)", label(ev.Target))
	}

	// non-composed: stops at the shadow root
	log = nil
	ev = dom.NewEvent("x", true, false)
	dom.Dispatch(btn, ev, invoke)
	if len(log) != 2 || log[1].cur != "#shadow(host)" {
		t.Errorf("non-composed: %v", log)
	}
	if ev.Target != nil {
		t.Errorf("targets in shadow trees must be cleared after dispatch, got %s", label(ev.Target))
	}
}

func TestComposedPathClosedShadow(t *testing.T) {
	doc := parse(`<div id=host></div>`)
	host := doc.GetElementByID("host")
	sr := attach(t, host, dom.ShadowClosed, `<span id=in></span>`)
	in := sr.GetElementByID("in")
	paths := map[string]string{}
	invoke := func(l *dom.Listener, ev *dom.Event) {
		paths[label(ev.CurrentTarget)] = labels(ev.ComposedPath())
	}
	in.Listeners().Add(&dom.Listener{Type: "x", Callback: new(int)})
	host.Listeners().Add(&dom.Listener{Type: "x", Callback: new(int)})
	ev := dom.NewEvent("x", true, false)
	ev.Composed = true
	dom.Dispatch(in, ev, invoke)
	if got := paths["in"]; got != "in,#shadow(host),host,BODY,HTML,#document" {
		t.Errorf("path seen inside = %s", got)
	}
	if got := paths["host"]; got != "host,BODY,HTML,#document" {
		t.Errorf("path seen outside closed tree = %s", got)
	}
}

func TestEventThroughSlot(t *testing.T) {
	doc := parse(`<div id=host><b id=light>l</b></div>`)
	host := doc.GetElementByID("host")
	sr := attach(t, host, dom.ShadowOpen, `<div id=box><slot id=s></slot></div>`)
	light := doc.GetElementByID("light")
	var path string
	light.Listeners().Add(&dom.Listener{Type: "x", Callback: new(int)})
	ev := dom.NewEvent("x", true, false)
	dom.Dispatch(light, ev, func(l *dom.Listener, ev *dom.Event) { path = labels(ev.ComposedPath()) })
	// even non-composed events from light DOM pass through the slot and the shadow root
	if path != "light,s,box,#shadow(host),host,BODY,HTML,#document" {
		t.Errorf("path = %s", path)
	}
	_ = sr
}

func TestRelatedTargetRetargeting(t *testing.T) {
	doc := parse(`<div id=host></div><p id=out></p>`)
	host := doc.GetElementByID("host")
	sr := attach(t, host, dom.ShadowOpen, `<i id=a></i><i id=b></i>`)
	a, b := sr.GetElementByID("a"), sr.GetElementByID("b")
	var hostSaw bool
	var rel []string
	for _, n := range []*dom.Node{a, host, &doc.Node} {
		n.Listeners().Add(&dom.Listener{Type: "mouseover", Callback: new(int)})
	}
	invoke := func(l *dom.Listener, ev *dom.Event) {
		if ev.CurrentTarget == host {
			hostSaw = true
		}
		rel = append(rel, label(ev.CurrentTarget)+":"+label(ev.RelatedTarget))
	}
	// moving between two nodes of the same shadow tree: the event must not
	// leak out to the host (target == relatedTarget after retargeting)
	ev := dom.NewEvent("mouseover", true, false)
	ev.Composed = true
	ev.RelatedTarget = b
	dom.Dispatch(a, ev, invoke)
	if hostSaw {
		t.Errorf("mouseover within one shadow tree reached the host: %v", rel)
	}
	// from outside: relatedTarget seen inside is the outside node
	rel, hostSaw = nil, false
	ev = dom.NewEvent("mouseover", true, false)
	ev.Composed = true
	ev.RelatedTarget = doc.GetElementByID("out")
	dom.Dispatch(a, ev, invoke)
	if strings.Join(rel, " ") != "a:out host:out #document:out" {
		t.Errorf("related = %v", rel)
	}
}

func TestFocusDelegationAndRetargetedActiveElement(t *testing.T) {
	doc := parse(`<div id=host></div>`)
	host := doc.GetElementByID("host")
	sr, _ := host.AttachShadow(dom.ShadowRootInit{DelegatesFocus: true})
	html.SetInnerHTML(sr, `<span>x</span><input id=i1><input id=i2>`)
	i1 := sr.GetElementByID("i1")
	if host.FocusDelegate() != i1 || host.FocusTarget() != i1 {
		t.Fatal("focus delegate")
	}
	if host.ClickFocusTarget() != i1 {
		t.Error("click focus target")
	}
	doc.SetFocus(i1, false)
	if doc.ActiveElement() != host {
		t.Errorf("document.activeElement should be retargeted to the host, got %s", label(doc.ActiveElement()))
	}
	if !host.HasState(dom.StateFocus) || !host.HasState(dom.StateFocusWithin) {
		t.Error(":focus / :focus-within on the host")
	}
	i1.Remove()
	if host.HasState(dom.StateFocus) || host.HasState(dom.StateFocusWithin) {
		t.Error("removing the focused element must clear host focus states")
	}
}

func TestCEStateAndCustomStates(t *testing.T) {
	doc := parse(`<x-foo id=x></x-foo><button id=b is=x-btn></button><div id=d></div>`)
	x, b, d := doc.GetElementByID("x"), doc.GetElementByID("b"), doc.GetElementByID("d")
	if x.CEState() != dom.CEUndefined || x.IsDefined() {
		t.Error("custom element name should be undefined")
	}
	if b.CEState() != dom.CEUndefined || b.IsValue() != "x-btn" {
		t.Error("is= should make a customized built-in candidate")
	}
	if d.CEState() != dom.CEUncustomized || !d.IsDefined() {
		t.Error("plain element")
	}
	x.AddCustomState("on")
	if !x.HasCustomState("on") || x.HasCustomState("off") {
		t.Error("custom state")
	}
	x.DeleteCustomState("on")
	if x.HasCustomState("on") {
		t.Error("delete custom state")
	}
	for _, n := range []string{"a-b", "x-é", "foo-bar.baz"} {
		if !dom.IsValidCustomElementName(n) {
			t.Errorf("%s should be valid", n)
		}
	}
	for _, n := range []string{"ab", "A-b", "a-B", "font-face", "-ab", "1-a"} {
		if dom.IsValidCustomElementName(n) {
			t.Errorf("%s should be invalid", n)
		}
	}
}

type ceLog struct{ ev []string }

func (l *ceLog) Connected(el *dom.Node)    { l.ev = append(l.ev, "connected:"+el.ID()) }
func (l *ceLog) Disconnected(el *dom.Node) { l.ev = append(l.ev, "disconnected:"+el.ID()) }
func (l *ceLog) Adopted(el *dom.Node, o, n *dom.Document) {
	l.ev = append(l.ev, "adopted:"+el.ID())
}
func (l *ceLog) AttributeChanged(el *dom.Node, local, ns, old string, hadOld bool, nv string, hasNew bool) {
	l.ev = append(l.ev, "attr:"+el.ID()+":"+local+":"+old+">"+nv)
}
func (l *ceLog) Cloned(el *dom.Node) { l.ev = append(l.ev, "cloned:"+el.LocalName) }

func TestCEHooks(t *testing.T) {
	doc := parse(`<div id=root></div>`)
	log := &ceLog{}
	doc.CustomElements = log
	el := doc.CreateElement("x-a")
	el.SetAttribute("id", "e")
	el.SetCEState(dom.CECustom)
	host := doc.CreateElement("div")
	sr, _ := host.AttachShadow(dom.ShadowRootInit{})
	inner := doc.CreateElement("x-b")
	inner.SetAttribute("id", "in")
	sr.AppendChild(inner) // not connected yet: no hook
	host.AppendChild(el)
	doc.GetElementByID("root").AppendChild(host)
	el.SetAttribute("data-k", "v")
	el.Remove()
	got := strings.Join(log.ev, " ")
	want := "connected:in connected:e attr:e:data-k:>v disconnected:e"
	if got != want {
		t.Errorf("hooks:\n got %s\nwant %s", got, want)
	}
	log.ev = nil
	other := dom.NewDocument()
	other.AdoptNode(el)
	el.Clone(false)
	if strings.Join(log.ev, " ") != "adopted:e" {
		t.Errorf("adopt/clone hooks: %v", log.ev)
	}
}
