package css

import (
	"strings"
	"testing"
	"time"
)

func buildWideTree(n int) (*tElem, []*tElem) {
	body := E("body", "")
	root := E("html", "", body)
	var all []*tElem
	for i := 0; i < n; i++ {
		d := E("div", "class=item.i"+itoa(i%50)+" id=e"+itoa(i), E("span", "class=label"), E("a", "href=x"))
		d.parent = body
		body.kids = append(body.kids, d)
		all = append(all, d, d.kids[0], d.kids[1])
	}
	return root, all
}

func TestPerformanceSanity(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	var b strings.Builder
	for i := 0; i < 3000; i++ {
		b.WriteString(".i" + itoa(i%50) + " .label:hover, #e" + itoa(i) + " > a, div.item:nth-child(" + itoa(i%7+1) + "n) span { color: red; margin: " + itoa(i%5) + "px; }\n")
	}
	start := time.Now()
	sheet := ParseStylesheet(b.String(), "", OriginAuthor)
	parse := time.Since(start)
	root, all := buildWideTree(1000)
	eng := NewEngine(DefaultUAStylesheet())
	eng.SetSheets([]*Stylesheet{sheet})
	start = time.Now()
	htmlCS := eng.Compute(root, nil, nil, PseudoNone)
	bodyCS := eng.Compute(root.kids[0], nil, htmlCS, PseudoNone)
	for _, el := range all {
		p := bodyCS
		if el.parent != root.kids[0] {
			p = eng.Compute(el.parent, nil, bodyCS, PseudoNone)
		}
		eng.Compute(el, nil, p, PseudoNone)
	}
	compute := time.Since(start)
	t.Logf("parse 3000 rules: %v; compute %d elements: %v", parse, len(all), compute)
	if parse > 5*time.Second || compute > 20*time.Second {
		t.Errorf("too slow")
	}
}

func TestPathologicalHas(t *testing.T) {
	root, _ := buildWideTree(2000)
	start := time.Now()
	l, err := ParseSelector(":has(:has-not-valid), body:has(div:has(span) ~ div a), :is(:is(:is(div div div div)))")
	if err == nil {
		for _, k := range root.kids[0].kids[:200] {
			l.Matches(k)
		}
	}
	l2, _ := ParseSelector("div:nth-last-child(n of :is(div, span) a ~ *)")
	for _, k := range root.kids[0].kids[:300] {
		l2.Matches(k)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("pathological selectors took %v", d)
	}
}
