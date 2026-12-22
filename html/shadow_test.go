package html

import (
	"strings"
	"testing"

	"browser/dom"
)

func TestDeclarativeShadowRoot(t *testing.T) {
	doc := ParseString(`<!doctype html><body><div id=host><template shadowrootmode=open shadowrootdelegatesfocus shadowrootserializable><style>p{}</style><p id=in>inner <slot></slot></p></template><span id=light>light</span></div>`, ParseOptions{})
	host := doc.GetElementByID("host")
	sr := host.ShadowRoot()
	if sr == nil {
		t.Fatal("no shadow root attached")
	}
	sh := sr.Shadow()
	if sh.Mode != dom.ShadowOpen || !sh.DelegatesFocus || !sh.Serializable || sh.Clonable || !sh.Declarative {
		t.Errorf("shadow root flags: %+v", *sh)
	}
	if host.FirstChild == nil || host.FirstChild.ID() != "light" || host.ChildCount() != 1 {
		t.Errorf("template should not be inserted; host children: %s", SerializeChildren(host))
	}
	if sr.GetElementByID("in") == nil {
		t.Errorf("shadow content missing: %q", SerializeChildren(sr))
	}
	if doc.GetElementByID("in") != nil {
		t.Error("shadow content leaked into the document tree")
	}
	if !sr.GetElementByID("in").IsConnected() {
		t.Error("shadow content should be connected")
	}
	light := doc.GetElementByID("light")
	slot := sr.GetElementByID("in").LastChild
	if light.AssignedSlot() != slot {
		t.Error("light child not assigned to the default slot")
	}
	// serialization round trip
	got := GetHTML(host, SerializeOptions{SerializableShadowRoots: true})
	want := `<template shadowrootmode="open" shadowrootdelegatesfocus="" shadowrootserializable=""><style>p{}</style><p id="in">inner <slot></slot></p></template><span id="light">light</span>`
	if got != want {
		t.Errorf("getHTML:\n got %s\nwant %s", got, want)
	}
	if got := GetHTML(host, SerializeOptions{}); strings.Contains(got, "template") {
		t.Errorf("getHTML without options included the shadow root: %s", got)
	}
	if got := SerializeChildren(host); strings.Contains(got, "template") {
		t.Errorf("innerHTML included the shadow root: %s", got)
	}
}

func TestDeclarativeShadowRootClosedAndNested(t *testing.T) {
	doc := ParseString(`<x-a id=a><template shadowrootmode="CLOSED" shadowrootclonable><x-b id=b><template shadowrootmode=open><i id=i>deep</i></template></x-b></template></x-a>`, ParseOptions{})
	a := doc.GetElementByID("a")
	sr := a.ShadowRoot()
	if sr == nil || sr.Shadow().Mode != dom.ShadowClosed || !sr.Shadow().Clonable {
		t.Fatal("closed clonable shadow root expected")
	}
	b := sr.GetElementByID("b")
	if b == nil || b.ShadowRoot() == nil || b.ShadowRoot().GetElementByID("i") == nil {
		t.Fatal("nested declarative shadow root missing")
	}
	// clone copies clonable shadow roots
	c := a.Clone(false)
	if c.ShadowRoot() == nil || c.ShadowRoot().GetElementByID("b") == nil {
		t.Error("clone lost the clonable shadow root")
	}
	if c.ShadowRoot().GetElementByID("b").ShadowRoot() != nil {
		t.Error("non-clonable nested shadow root was cloned")
	}
}

func TestDeclarativeShadowRootRejected(t *testing.T) {
	// invalid host (a), invalid mode, second template, innerHTML
	doc := ParseString(`<a id=a><template shadowrootmode=open>x</template></a><div id=d><template shadowrootmode=bogus>y</template></div><div id=e><template shadowrootmode=open>1</template><template shadowrootmode=open>2</template></div>`, ParseOptions{})
	if a := doc.GetElementByID("a"); a.ShadowRoot() != nil || a.FirstChild == nil || !a.FirstChild.IsHTMLElement("template") {
		t.Error("<a> must not get a shadow root; template stays")
	}
	if d := doc.GetElementByID("d"); d.ShadowRoot() != nil || !d.FirstChild.IsHTMLElement("template") {
		t.Error("bogus mode must give a normal template")
	}
	e := doc.GetElementByID("e")
	if e.ShadowRoot() == nil || e.ShadowRoot().TextContent() != "1" || !e.FirstChild.IsHTMLElement("template") {
		t.Errorf("second declarative template should stay a template: %s", SerializeChildren(e))
	}
	div := doc.CreateElement("div")
	if err := SetInnerHTML(div, `<div><template shadowrootmode=open>z</template></div>`); err != nil {
		t.Fatal(err)
	}
	if div.FirstChild.ShadowRoot() != nil {
		t.Error("innerHTML must not create declarative shadow roots")
	}
	if err := SetHTMLUnsafe(div, `<div><template shadowrootmode=open>z</template></div>`); err != nil {
		t.Fatal(err)
	}
	if sr := div.FirstChild.ShadowRoot(); sr == nil || sr.TextContent() != "z" {
		t.Error("setHTMLUnsafe should create declarative shadow roots")
	}
	if sr := div.FirstChild.ShadowRoot(); sr != nil && sr.OwnerDocument != doc {
		t.Error("shadow root not adopted into the document")
	}
	d2 := ParseHTMLUnsafe(`<div id=h><template shadowrootmode=open><b>q</b></template></div>`, "")
	if d2.GetElementByID("h").ShadowRoot() == nil {
		t.Error("parseHTMLUnsafe")
	}
	d3 := ParseString(`<div id=h><template shadowrootmode=open><b>q</b></template></div>`, ParseOptions{NoDeclarativeShadowRoots: true})
	if d3.GetElementByID("h").ShadowRoot() != nil {
		t.Error("NoDeclarativeShadowRoots ignored")
	}
}

func TestDeclarativeShadowDepthBounded(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 400; i++ {
		sb.WriteString("<div><template shadowrootmode=open>")
	}
	doc := ParseString(sb.String(), ParseOptions{})
	// must not panic or recurse unboundedly; depth is capped
	max := 0
	doc.WalkShadowIncluding(func(n *dom.Node) bool {
		if d := n.ShadowDepth(); d > max {
			max = d
		}
		return true
	})
	if max > dom.MaxShadowDepth {
		t.Errorf("shadow depth %d exceeds the cap", max)
	}
	_ = GetHTML(doc.Body(), SerializeOptions{SerializableShadowRoots: true})
	_ = doc.Body().Clone(true)
}
