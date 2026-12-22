package style

import (
	"testing"

	"browser/html"
)

func TestLegacyColor(t *testing.T) {
	for in, want := range map[string]string{
		"red": "red", "#f00": "#f00", "ff0000": "#ff0000", "#ff0000": "#ff0000",
		"chucknorris": "#c00000", "#1234567": "#124570", "fff": "#0f0f0f", "  Blue ": "blue",
	} {
		got, ok := legacyColor(in)
		if !ok || got != want {
			t.Errorf("legacyColor(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := legacyColor("transparent"); ok {
		t.Error("transparent should be ignored")
	}
}

func TestHTMLHints(t *testing.T) {
	doc := html.ParseString(`<!doctype html><style>.w{width:50px}</style><body bgcolor=red text="#00ff00">
	<table id=t border=2 cellpadding=5 width=80% align=center><tr><td id=c bgcolor=blue valign=top align=right nowrap>x</td></tr></table>
	<img id=i width=100 height=50 class=w><font id=f size=+2 color=navy face="Arial, Helvetica">t</font>
	<p id=p align=center>c</p><hr id=h size=4 noshade></body>`, html.ParseOptions{})
	r := NewResolver(doc)
	get := func(id, prop string) string { return r.Style(doc.GetElementByID(id)).GetPropertyValue(prop) }
	body := r.Style(doc.Body())
	if v := body.GetPropertyValue("background-color"); v != "rgb(255, 0, 0)" {
		t.Errorf("body bgcolor: %q", v)
	}
	if v := body.GetPropertyValue("color"); v != "rgb(0, 255, 0)" {
		t.Errorf("body text: %q", v)
	}
	checks := [][3]string{
		{"t", "width", "80%"}, {"t", "border-top-width", "2px"}, {"t", "border-top-style", "outset"},
		{"t", "margin-left", "auto"},
		{"c", "background-color", "rgb(0, 0, 255)"}, {"c", "padding-left", "5px"}, {"c", "vertical-align", "top"},
		{"c", "white-space", "nowrap"}, {"c", "border-top-width", "1px"}, {"c", "border-top-style", "inset"},
		{"i", "width", "50px"}, // author rule beats hint
		{"i", "height", "50px"},
		{"f", "font-size", "24px"}, {"f", "color", "rgb(0, 0, 128)"},
		{"p", "text-align", "center"},
		{"h", "height", "2px"},
	}
	for _, c := range checks {
		if v := get(c[0], c[1]); v != c[2] {
			t.Errorf("#%s %s = %q, want %q", c[0], c[1], v, c[2])
		}
	}
}

func TestSVGPresentationAttributes(t *testing.T) {
	doc := html.ParseString(`<!doctype html><style>.s{stroke:green}</style><svg><rect id=r fill="red" stroke="blue" class=s stroke-width="3" width="10" height="20"/><g fill="yellow"><circle id=c r=5 /></g></svg>`, html.ParseOptions{})
	r := NewResolver(doc)
	rs := r.Style(doc.GetElementByID("r"))
	if v := rs.GetPropertyValue("fill"); v != "rgb(255, 0, 0)" {
		t.Errorf("fill = %q", v)
	}
	if v := rs.GetPropertyValue("stroke"); v != "rgb(0, 128, 0)" {
		t.Errorf("stroke (author rule should win) = %q", v)
	}
	if v := rs.GetPropertyValue("stroke-width"); v != "3px" {
		t.Errorf("stroke-width = %q", v)
	}
	if v := r.Style(doc.GetElementByID("c")).GetPropertyValue("fill"); v != "rgb(255, 255, 0)" {
		t.Errorf("inherited fill = %q", v)
	}
}
