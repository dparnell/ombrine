package layout

import (
	"os"
	"testing"
)

func TestShadowFlatTreeBoxes(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=host style="width:300px">
		<template shadowrootmode=open><style>:host{display:block} .a{height:30px} .b{height:20px}</style>
		<div id=top class=a></div><slot name=s></slot><div id=mid class=b></div><slot></slot><slot name=empty><div id=fb style="height:7px"></div></slot></template>
		<div id=named slot=s style="height:10px"></div><div id=dflt style="height:5px"></div><div id=hidden slot=nowhere style="height:100px"></div></div>
		<div id=after style="height:1px"></div>`, 800, 600)
	host := p.doc.GetElementByID("host")
	sr := host.ShadowRoot()
	if sr == nil {
		t.Fatal("no shadow root")
	}
	box := func(n string) (float64, float64, bool) {
		el := sr.GetElementByID(n)
		if el == nil {
			el = p.doc.GetElementByID(n)
		}
		r, ok := p.tr.BorderBox(el)
		return r.Min.Y, r.H(), ok
	}
	// shadow content renders in place of the light children, slots
	// (display: contents) splice in their assigned nodes
	order := []struct {
		id   string
		y, h float64
	}{{"top", 0, 30}, {"named", 30, 10}, {"mid", 40, 20}, {"dflt", 60, 5}, {"fb", 65, 7}}
	for _, o := range order {
		y, h, ok := box(o.id)
		if !ok {
			t.Errorf("#%s has no box", o.id)
			continue
		}
		if !near(y, o.y) || !near(h, o.h) {
			t.Errorf("#%s y=%.1f h=%.1f, want y=%.1f h=%.1f", o.id, y, h, o.y, o.h)
		}
	}
	if _, _, ok := box("hidden"); ok {
		t.Error("an unassigned child of a shadow host must not get a box")
	}
	p.expectY("after", 72)
}

func TestShadowSlottedTextInheritsFromSlot(t *testing.T) {
	p := layoutHTML(t, reset+`<div id=host><template shadowrootmode=open><style>slot{font-size:40px;line-height:50px}</style><p style="margin:0" id=p><slot></slot></p></template>Big text</div>`, 800, 600)
	text := p.doc.GetElementByID("host").LastChild
	rects := p.tr.ClientRects(text)
	if len(rects) == 0 {
		t.Fatal("slotted text has no box")
	}
	if h := rects[0].H(); h < 35 {
		t.Errorf("slotted text height = %.1f, want a 40px font (styled by its slot)", h)
	}
}

func TestShadowRenderPage(t *testing.T) {
	src, err := os.ReadFile("testdata/shadow.html")
	if err != nil {
		t.Skip(err)
	}
	p := layoutHTML(t, string(src), 900, 560)
	if p.doc.GetElementByID("host3").ShadowRoot() == nil {
		t.Fatal("declarative shadow root missing")
	}
	for _, n := range p.doc.GetElementByID("host3").Children() {
		if _, ok := p.tr.BorderBox(n); ok {
			t.Errorf("unslotted light child <%s> rendered", n.LocalName)
		}
	}
}
