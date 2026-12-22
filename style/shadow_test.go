package style

import (
	"testing"

	"browser/css"
	"browser/dom"
	"browser/html"
)

// shadowDoc builds a document whose #host gets an open shadow root with the
// given inner HTML.
func shadowDoc(t *testing.T, page, shadow string) (*dom.Document, *dom.Node) {
	t.Helper()
	doc := html.ParseString(page, html.ParseOptions{})
	host := doc.GetElementByID("host")
	sr, err := host.AttachShadow(dom.ShadowRootInit{Mode: dom.ShadowOpen})
	if err != nil {
		t.Fatal(err)
	}
	if err := html.SetInnerHTML(sr, shadow); err != nil {
		t.Fatal(err)
	}
	return doc, sr
}

func color(r *Resolver, n *dom.Node) string { return r.Style(n).GetPropertyValue("color") }

func TestShadowScopedSheets(t *testing.T) {
	doc, sr := shadowDoc(t, `<!doctype html><style>p { color: red } x-a { color: blue }</style>
		<p id=light>light</p><x-a id=host></x-a>`,
		`<style>p { color: green } :host { color: rgb(1, 2, 3); display: block }</style><p id=in>inner</p><span id=sp>s</span>`)
	r := NewResolver(doc)
	if got := color(r, doc.GetElementByID("light")); got != "rgb(255, 0, 0)" {
		t.Errorf("light p = %s (shadow sheet leaked?)", got)
	}
	in := sr.GetElementByID("in")
	if got := color(r, in); got != "rgb(0, 128, 0)" {
		t.Errorf("shadow p = %s (document sheet leaked or shadow sheet missing)", got)
	}
	host := doc.GetElementByID("host")
	// the document rule (outer context) beats :host (inner context)
	if got := color(r, host); got != "rgb(0, 0, 255)" {
		t.Errorf("host color = %s, want document rule to win", got)
	}
	if got := r.Style(host).GetPropertyValue("display"); got != "block" {
		t.Errorf(":host display = %s", got)
	}
	// inheritance into the shadow tree goes through the host
	if got := color(r, sr.GetElementByID("sp")); got != "rgb(0, 0, 255)" {
		t.Errorf("shadow span inherits %s", got)
	}
}

func TestHostImportantAndFunctional(t *testing.T) {
	doc, _ := shadowDoc(t, `<!doctype html><style>#host { color: blue }</style>
		<div class=dark><x-b id=host class=on></x-b></div>`,
		`<style>:host(.on) { color: red !important } :host-context(.dark) { background-color: black }
		:host(.off) { border-top-style: solid }</style>`)
	r := NewResolver(doc)
	host := doc.GetElementByID("host")
	if got := color(r, host); got != "rgb(255, 0, 0)" {
		t.Errorf("!important :host() should beat normal outer rule, got %s", got)
	}
	if got := r.Style(host).GetPropertyValue("background-color"); got != "rgb(0, 0, 0)" {
		t.Errorf(":host-context bg = %s", got)
	}
	if got := r.Style(host).GetPropertyValue("border-top-style"); got != "none" {
		t.Errorf(":host(.off) matched: %s", got)
	}
}

func TestSlottedAndFlatInheritance(t *testing.T) {
	doc, sr := shadowDoc(t, `<!doctype html><style>.l { font-size: 10px }</style>
		<x-c id=host><span id=a slot=s1>a</span><b id=b>b</b><i id=un slot=none>u</i>text</x-c>`,
		`<style>::slotted(span) { color: red } ::slotted(*) { font-weight: 700 } slot[name=s1] { font-size: 30px }
		div { color: green } span { color: blue }</style>
		<div><slot name=s1></slot></div><slot id=def></slot>`)
	r := NewResolver(doc)
	a := doc.GetElementByID("a")
	if got := color(r, a); got != "rgb(255, 0, 0)" {
		t.Errorf("::slotted(span) color = %s", got)
	}
	if fw := r.Style(a).GetPropertyValue("font-weight"); fw != "700" {
		t.Errorf("::slotted(*) weight = %s", fw)
	}
	// a inherits font-size from its slot (flat tree), not from the host
	if fs := r.Style(a).FontSize; fs != 30 {
		t.Errorf("slotted font-size = %v, want 30 (inherited from slot)", fs)
	}
	b := doc.GetElementByID("b")
	// b is in the default slot, whose parent is the shadow root: inherits host color
	if got := color(r, b); got != "rgb(0, 0, 0)" {
		t.Errorf("default slotted b color = %s", got)
	}
	if fw := r.Style(b).GetPropertyValue("font-weight"); fw != "700" {
		t.Errorf("b weight = %s", fw)
	}
	// shadow-scoped "span" rule does not match light DOM spans
	if r.Style(a).GetPropertyValue("color") == "rgb(0, 0, 255)" {
		t.Error("shadow span rule matched slotted light element")
	}
	if doc.GetElementByID("un").AssignedSlot() != nil {
		t.Error("unassigned element has a slot")
	}
	// the text node is assigned to the default slot
	host := doc.GetElementByID("host")
	if host.LastChild.AssignedSlot() != sr.GetElementByID("def") {
		t.Error("text not assigned to default slot")
	}
	if fs := r.Style(host.LastChild).FontSize; fs != 16 {
		t.Errorf("slotted text style font-size %v", fs)
	}
}

func TestPartAndExportParts(t *testing.T) {
	doc := html.ParseString(`<!doctype html><style>
		x-outer::part(label) { color: red }
		x-outer::part(thumb):hover { color: lime }
		x-outer::part(inner-label) { font-weight: 700 }
		#host::part(label) { text-decoration-line: underline }
	</style><x-outer id=host></x-outer>`, html.ParseOptions{})
	host := doc.GetElementByID("host")
	sr, _ := host.AttachShadow(dom.ShadowRootInit{})
	html.SetInnerHTML(sr, `<style>[part~=label] { color: blue }</style><span id=lab part="label x">L</span><span id=th part=thumb>T</span><x-inner id=inner exportparts="label: inner-label"></x-inner>`)
	inner := sr.GetElementByID("inner")
	isr, _ := inner.AttachShadow(dom.ShadowRootInit{})
	html.SetInnerHTML(isr, `<b id=deep part=label>D</b>`)
	r := NewResolver(doc)
	lab := sr.GetElementByID("lab")
	if got := color(r, lab); got != "rgb(255, 0, 0)" {
		t.Errorf("::part(label) color = %s (outer ::part should beat inner rule)", got)
	}
	if got := r.Style(lab).GetPropertyValue("text-decoration-line"); got != "underline" {
		t.Errorf("#host::part = %s", got)
	}
	th := sr.GetElementByID("th")
	if got := color(r, th); got == "rgb(0, 255, 0)" {
		t.Errorf("::part(thumb):hover matched without hover")
	}
	th.SetState(dom.StateHover, true)
	r.Invalidate()
	if got := color(r, th); got != "rgb(0, 255, 0)" {
		t.Errorf("::part(thumb):hover = %s", got)
	}
	deep := isr.GetElementByID("deep")
	if got := r.Style(deep).GetPropertyValue("font-weight"); got != "700" {
		t.Errorf("exportparts: font-weight = %s", got)
	}
	if got := color(r, deep); got == "rgb(255, 0, 0)" {
		t.Errorf("non-exported part name matched from outside")
	}
}

func TestDefinedAndCustomState(t *testing.T) {
	doc := html.ParseString(`<!doctype html><style>
		:not(:defined) { display: none }
		x-d:state(open) { color: red }
	</style><x-d id=d></x-d><div id=plain></div>`, html.ParseOptions{})
	r := NewResolver(doc)
	d := doc.GetElementByID("d")
	if !r.Style(d).Display.IsNone() {
		t.Error("undefined custom element should match :not(:defined)")
	}
	if r.Style(doc.GetElementByID("plain")).Display.IsNone() {
		t.Error("plain element is defined")
	}
	d.SetCEState(dom.CECustom)
	d.AddCustomState("open")
	if r.Style(d).Display.IsNone() {
		t.Error("custom element should be :defined")
	}
	if got := color(r, d); got != "rgb(255, 0, 0)" {
		t.Errorf(":state(open) = %s", got)
	}
}

func TestShadowQuerySelectorScope(t *testing.T) {
	doc, sr := shadowDoc(t, `<!doctype html><div class=a><x-e id=host></x-e></div>`, `<p><i id=i></i></p>`)
	// combinators do not leave the shadow tree through the host
	if n, _ := sr.QuerySelector(".a i"); n != nil {
		t.Error("selector matched across the shadow boundary")
	}
	if n, _ := sr.QuerySelector("p i"); n == nil || n.ID() != "i" {
		t.Error("p i inside shadow root")
	}
	if n, _ := doc.QuerySelector("i"); n != nil {
		t.Error("document querySelector entered shadow tree")
	}
	_ = css.PseudoNone
}

func TestAdoptedShadowSheets(t *testing.T) {
	doc, sr := shadowDoc(t, `<!doctype html><x-f id=host></x-f>`, `<p id=p>x</p>`)
	r := NewResolver(doc)
	r.SetAdoptedSheets(sr, []*css.Stylesheet{css.ParseStylesheet("p { color: rgb(9, 9, 9) }", "", css.OriginAuthor)})
	if got := color(r, sr.GetElementByID("p")); got != "rgb(9, 9, 9)" {
		t.Errorf("adopted sheet color = %s", got)
	}
}
