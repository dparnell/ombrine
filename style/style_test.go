package style

import (
	"testing"

	"browser/css"
	"browser/html"
)

func TestPipeline(t *testing.T) {
	doc := html.ParseString(`<!doctype html><html><head><style>
		:root { --accent: rgb(10, 20, 30) }
		p { color: var(--accent); margin: 1em 2px }
		.big { font-size: 32px }
		div > p:first-child::before { content: "x" }
	</style></head><body><div><p class=big id=a>Hi</p><p style="color: red">b</p></div></body></html>`, html.ParseOptions{})
	r := NewResolver(doc)
	a := doc.GetElementByID("a")
	cs := r.Style(a)
	if cs.FontSize != 32 {
		t.Fatalf("font-size = %v", cs.FontSize)
	}
	if got := cs.GetPropertyValue("color"); got != "rgb(10, 20, 30)" {
		t.Fatalf("color = %q", got)
	}
	if got := cs.GetPropertyValue("margin-top"); got != "32px" {
		t.Fatalf("margin-top = %q", got)
	}
	if cs := r.Style(a.FirstChild); cs.FontSize != 32 {
		t.Fatalf("text node style")
	}
	if got := r.Style(a.NextSibling).GetPropertyValue("color"); got != "rgb(255, 0, 0)" {
		t.Fatalf("inline color = %q", got)
	}
	if r.PseudoStyle(a, css.PseudoBefore) == nil {
		t.Fatal("expected ::before style")
	}
	n, err := doc.QuerySelector("div > p.big")
	if err != nil || n != a {
		t.Fatalf("querySelector: %v %v", n, err)
	}
	if _, err := doc.QuerySelector("p[["); err == nil {
		t.Fatal("expected syntax error")
	}
	// mutation invalidates
	a.SetAttribute("class", "")
	if cs := r.Style(a); cs.FontSize == 32 {
		t.Fatal("style not invalidated after class change")
	}
	body := r.Style(doc.Body())
	if body.GetPropertyValue("margin-top") != "8px" {
		t.Fatalf("UA body margin = %q", body.GetPropertyValue("margin-top"))
	}
}

func TestDeepInheritance(t *testing.T) {
	doc := html.ParseString(`<!doctype html><body style="color: rgb(1, 2, 3)"></body>`, html.ParseOptions{})
	r := NewResolver(doc)
	n := doc.Body()
	for i := 0; i < 5000; i++ { // (css descendant matching is O(depth) per element)
		c := doc.CreateElement("div")
		n.AppendChild(c)
		n = c
	}
	if got := r.Style(n).GetPropertyValue("color"); got != "rgb(1, 2, 3)" {
		t.Fatalf("deep inherited color = %q", got)
	}
}
