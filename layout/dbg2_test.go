package layout

import (
	"testing"

	"browser/html"
	"browser/resource"
	"browser/style"
)

// TestLayoutCacheNested checks that each nested flex item is laid out only a
// bounded number of times thanks to the fc item layout cache.
func TestLayoutCacheNested(t *testing.T) {
	doc := html.ParseString("<!doctype html><body></body>", html.ParseOptions{})
	cur := doc.Body()
	for i := 0; i < 30; i++ {
		e := doc.CreateElement("div")
		e.SetAttribute("style", "display:flex;flex-direction:column")
		if i == 25 {
			e.SetAttribute("id", "t")
		}
		cur.AppendChild(e)
		cur.AppendChild(doc.CreateTextNode("x y"))
		cur = e
	}
	tn := doc.GetElementByID("t")
	performed := 0
	layoutHook = func(b *Box, hit bool) {
		if b.Node == tn && !hit {
			performed++
		}
	}
	defer func() { layoutHook = nil }()
	r := style.NewResolver(doc)
	Layout(doc, r, resource.Null{}, Viewport{W: 800, H: 600, DPR: 1})
	if performed > 8 {
		t.Errorf("nested item laid out %d times", performed)
	}
}
