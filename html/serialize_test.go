package html

import (
	"strings"
	"testing"

	"browser/dom"
)

func TestSerialize(t *testing.T) {
	cases := []struct{ in, want string }{
		{`<p class="a&quot;b">x &amp; y &lt; z &gt; &nbsp;</p>`,
			`<p class="a&quot;b">x &amp; y &lt; z &gt; &nbsp;</p>`},
		{`<a title="<>&amp;">t</a>`, `<a title="&lt;&gt;&amp;">t</a>`},
		{`<br><img src=x><input disabled><hr>`, `<br><img src="x"><input disabled=""><hr>`},
		{`<script>if (a < b && c) {}</script><style>a > b {}</style>`, `<script>if (a < b && c) {}</script><style>a > b {}</style>`},
		{`<textarea>&lt;b&gt;</textarea>`, `<textarea>&lt;b&gt;</textarea>`},
		{`<pre>
x</pre>`, `<pre>x</pre>`},
		{`<svg viewBox="0 0 1 1" xlink:href="a" xml:lang="en"><foreignObject/></svg>`,
			`<svg viewBox="0 0 1 1" xlink:href="a" xml:lang="en"><foreignObject></foreignObject></svg>`},
		{`<template><td>x</td></template>`, `<template><td>x</td></template>`},
		{`<!--c--><?pi data?>`, `<!--c--><?pi data?>`},
		{`<xmp>&amp;<b></xmp>`, `<xmp>&amp;<b></xmp>`},
	}
	for _, c := range cases {
		nodes := ParseFragmentString(c.in, nil, ParseOptions{})
		var sb strings.Builder
		for _, n := range nodes {
			sb.WriteString(Serialize(n))
		}
		if sb.String() != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.in, sb.String(), c.want)
		}
	}
}

func TestSerializeDocument(t *testing.T) {
	doc := ParseString("<!DOCTYPE html><title>x</title><p>y", ParseOptions{})
	want := "<!DOCTYPE html><html><head><title>x</title></head><body><p>y</p></body></html>"
	if got := Serialize(&doc.Node); got != want {
		t.Fatalf("got %s", got)
	}
	if got := OuterHTML(doc.Body()); got != "<body><p>y</p></body>" {
		t.Fatalf("outer %s", got)
	}
	if got := InnerHTML(doc.Body()); got != "<p>y</p>" {
		t.Fatalf("inner %s", got)
	}
}

func TestSerializeNoscript(t *testing.T) {
	on := ParseString("<body><noscript>&lt;p&gt;</noscript>", ParseOptions{ScriptingEnabled: true})
	if got := InnerHTML(on.Body()); got != "<noscript>&lt;p&gt;</noscript>" {
		t.Errorf("scripting on: %s", got)
	}
}

func TestSerializeDeepNoStackOverflow(t *testing.T) {
	doc := dom.NewDocument()
	root := doc.CreateElement("body")
	cur := root
	for i := 0; i < 200000; i++ {
		d := doc.CreateElement("div")
		cur.AppendChild(d)
		cur = d
	}
	s := SerializeChildren(root)
	if !strings.HasPrefix(s, "<div><div>") || !strings.HasSuffix(s, "</div></div>") {
		t.Fatal("bad output")
	}
}

func TestRoundTrip(t *testing.T) {
	inputs := []string{
		"<!DOCTYPE html><table><tr><td>a<b>b</table><select><option>1</select>",
		"<svg><g><path d='M0'/></g></svg><math><mi>x</mi></math>",
		"<template><tr><td>1</template><ul><li>a<li>b</ul>",
	}
	for _, in := range inputs {
		a := Serialize(&ParseString(in, ParseOptions{}).Node)
		b := Serialize(&ParseString(a, ParseOptions{}).Node)
		if a != b {
			t.Errorf("round trip unstable:\n %s\n %s", a, b)
		}
	}
}

func TestFragmentAPIs(t *testing.T) {
	doc := ParseString("<div id=d><span>old</span></div><table id=t></table><template id=tp></template>", ParseOptions{})
	d := doc.GetElementByID("d")
	if err := SetInnerHTML(d, "<b>new</b> text"); err != nil {
		t.Fatal(err)
	}
	if got := InnerHTML(d); got != "<b>new</b> text" {
		t.Fatalf("innerHTML %s", got)
	}
	if d.FirstChild.OwnerDocument != doc {
		t.Fatal("not adopted")
	}
	tb := doc.GetElementByID("t")
	SetInnerHTML(tb, "<tr><td>c")
	if got := InnerHTML(tb); got != "<tbody><tr><td>c</td></tr></tbody>" {
		t.Fatalf("table innerHTML %s", got)
	}
	tp := doc.GetElementByID("tp")
	SetInnerHTML(tp, "<td>x</td>")
	if tp.FirstChild != nil || tp.TemplateContent.FirstChild == nil {
		t.Fatal("template innerHTML should go to contents")
	}
	if got := InnerHTML(tp); got != "<td>x</td>" {
		t.Fatalf("template innerHTML %s", got)
	}
	if err := InsertAdjacentHTML(d, "beforebegin", "<i>before</i>"); err != nil {
		t.Fatal(err)
	}
	if err := InsertAdjacentHTML(d, "beforeend", "<u>end</u>"); err != nil {
		t.Fatal(err)
	}
	if got := InnerHTML(doc.Body())[:len("<i>before</i><div id=\"d\">")]; got != `<i>before</i><div id="d">` {
		t.Fatalf("insertAdjacent: %s", InnerHTML(doc.Body()))
	}
	if err := InsertAdjacentHTML(d, "bogus", "x"); dom.ExceptionName(err) != "SyntaxError" {
		t.Fatalf("expected SyntaxError, got %v", err)
	}
	if err := SetOuterHTML(d, "<p>replaced</p>"); err != nil {
		t.Fatal(err)
	}
	if doc.GetElementByID("d") != nil || !strings.Contains(InnerHTML(doc.Body()), "<p>replaced</p>") {
		t.Fatalf("outerHTML: %s", InnerHTML(doc.Body()))
	}
	nodes, err := ParseFragment(strings.NewReader("<li>a<li>b"), doc.CreateElement("ul"))
	if err != nil || len(nodes) != 2 {
		t.Fatalf("ParseFragment: %v %d", err, len(nodes))
	}
}

func TestParseReader(t *testing.T) {
	doc, err := Parse(strings.NewReader("<p>hi"), ParseOptions{URL: "https://example.com/a/b"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Body().TextContent() != "hi" {
		t.Fatal("bad body")
	}
	if doc.URL != "https://example.com/a/b" {
		t.Fatalf("URL %q", doc.URL)
	}
	if doc.Mode != dom.Quirks {
		t.Fatal("expected quirks mode without doctype")
	}
	if ParseString("<!doctype html>", ParseOptions{}).Mode != dom.NoQuirks {
		t.Fatal("expected no-quirks")
	}
}

func TestOnError(t *testing.T) {
	var codes []string
	ParseString("<p></x>\x00", ParseOptions{OnError: func(code string, line, col int) {
		codes = append(codes, code)
	}})
	if len(codes) == 0 {
		t.Fatal("no parse errors reported")
	}
}
