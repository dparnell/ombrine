package layout

import (
	"testing"
	"time"

	"browser/html"
	"browser/resource"
	"browser/style"
)

// TestDeepNestingStyles nests 2000 levels of each formatting context type:
// layout must stay roughly linear (no exponential re-layout) and never fail.
func TestDeepNestingStyles(t *testing.T) {
	for _, st := range []string{"float:left", "display:grid", "display:inline-block", "display:table-cell",
		"display:flex;flex-direction:column", "position:absolute", "overflow:hidden;float:right;width:50%",
		"display:inline-flex;align-items:baseline", "display:grid;grid-template-columns:auto 1fr", "display:flex;flex-wrap:wrap"} {
		doc := html.ParseString("<!doctype html><body></body>", html.ParseOptions{})
		cur := doc.Body()
		for i := 0; i < 2000; i++ {
			e := doc.CreateElement("div")
			e.SetAttribute("style", st)
			cur.AppendChild(e)
			cur.AppendChild(doc.CreateTextNode("x y"))
			cur = e
		}
		cur.AppendChild(doc.CreateTextNode("deep text"))
		r := style.NewResolver(doc)
		start := time.Now()
		tr := Layout(doc, r, resource.Null{}, Viewport{W: 800, H: 600, DPR: 1})
		d := time.Since(start)
		if tr.err != nil {
			t.Errorf("%s: %v", st, tr.err)
		}
		if tr.lc.work > tr.lc.budget {
			t.Errorf("%s: work budget exceeded (%d > %d)", st, tr.lc.work, tr.lc.budget)
		}
		if d > 2*time.Second {
			t.Errorf("%s: took %v", st, d)
		}
	}
}
