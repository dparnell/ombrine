package engine

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"browser/layout"
)

func TestTextGrid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><style>body{margin:0;font:30px serif}h1{margin:0}</style>
<h1>Hello world</h1>
<p>Some <a href="/next">next page</a> text.</p><p style="width:12em">and <b>bold</b> words wrap over several lines here</p>
<div style="position:absolute;top:160px;left:0"><img alt="logo" src="missing.png" width=50 height=20></div>`))
	}))
	defer srv.Close()
	old := layout.ScrollbarSize
	layout.ScrollbarSize = 0
	defer func() { layout.ScrollbarSize = old }()
	cw := TextCellWidth(nil)
	tp := newTestPage(t, false, func(c *Config) { c.Width = int(40 * cw); c.Height = 400 })
	tp.load(srv.URL)
	var g *TextGrid
	tp.do(func(d *Doc) { g = d.TextGrid() })
	out := g.String()
	t.Logf("\n%s", out)
	if len(g.Rows) < 3 || g.Rows[0] != "Hello world" {
		t.Fatalf("first row = %q", g.Rows)
	}
	if !strings.Contains(out, "Some next page[1] text.") {
		t.Fatalf("link row missing:\n%s", out)
	}
	if !strings.Contains(out, "\nand bold words wrap\nover several lines\nhere\n") {
		t.Fatalf("collapsible spaces mishandled:\n%s", out)
	}
	if !strings.Contains(out, "[logo]") {
		t.Fatalf("image alt missing:\n%s", out)
	}
	if len(g.Links) != 1 || g.Links[0].URL != srv.URL+"/next" || g.Links[0].Text != "next page" {
		t.Fatalf("links = %+v", g.Links)
	}
	for _, r := range g.Rows {
		if len([]rune(r)) > 40+3 {
			t.Fatalf("row wider than 40 cells: %q", r)
		}
	}
}
