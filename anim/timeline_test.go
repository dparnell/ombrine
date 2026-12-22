package anim

import (
	"math"
	"strings"
	"testing"
	"time"

	"browser/css"
	"browser/dom"
	"browser/html"
	"browser/style"
)

type fixture struct {
	t      *testing.T
	doc    *dom.Document
	r      *style.Resolver
	tl     *Timeline
	events []Event
}

func setup(t *testing.T, src string) *fixture {
	doc := html.ParseString(src, html.ParseOptions{})
	f := &fixture{t: t, doc: doc, r: style.NewResolver(doc), tl: New()}
	f.tl.OnEvent = func(e Event) { f.events = append(f.events, e) }
	return f
}

func (f *fixture) at(ms int) bool {
	ch := f.tl.Update(f.doc, f.r, time.Duration(ms)*time.Millisecond)
	if ch {
		f.r.Invalidate()
	}
	return ch
}

// style returns the animated style of #id (as the resolver hook would).
func (f *fixture) style(id string) *css.ComputedStyle {
	n := f.doc.GetElementByID(id)
	return f.tl.Apply(n, f.r.Style(n))
}

func (f *fixture) eventTypes() string {
	var s []string
	for _, e := range f.events {
		s = append(s, e.Type+":"+e.Name)
	}
	return strings.Join(s, " ")
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.02 }

func TestKeyframeAnimation(t *testing.T) {
	f := setup(t, `<style>@keyframes slide { from { margin-left: 0 } to { margin-left: 100px } }
	#a { animation: slide 1s linear 2 }</style><div id=a></div>`)
	f.at(0)
	if !strings.Contains(f.eventTypes(), "animationstart:slide") {
		t.Errorf("events after start: %s", f.eventTypes())
	}
	f.at(250)
	if ml := f.style("a").MarginLeft.Value; !near(ml, 25) {
		t.Errorf("margin-left at 250ms = %v, want 25", ml)
	}
	if !f.tl.Running() {
		t.Errorf("timeline should be running")
	}
	f.at(1500)
	if ml := f.style("a").MarginLeft.Value; !near(ml, 50) {
		t.Errorf("margin-left at 1.5s = %v, want 50", ml)
	}
	if !strings.Contains(f.eventTypes(), "animationiteration:slide") {
		t.Errorf("no iteration event: %s", f.eventTypes())
	}
	f.at(2100)
	if ml := f.style("a").MarginLeft.Value; ml != 0 {
		t.Errorf("after the end (fill none) margin-left = %v, want 0", ml)
	}
	if !strings.HasSuffix(f.eventTypes(), "animationend:slide") {
		t.Errorf("events: %s", f.eventTypes())
	}
	if e := f.events[len(f.events)-1]; !near(e.ElapsedTime, 2) {
		t.Errorf("animationend elapsedTime = %v", e.ElapsedTime)
	}
	if f.tl.Running() {
		t.Errorf("timeline should be idle")
	}
}

func TestAnimationFillDelayDirection(t *testing.T) {
	f := setup(t, `<style>@keyframes fade { 0% { opacity: 0.2 } 50% { opacity: 1 } 100% { opacity: 0.6 } }
	#a { animation: fade 2s linear 1s both alternate 2 }
	#b { animation: fade 1s linear forwards reverse }</style><div id=a></div><div id=b></div>`)
	f.at(0)
	if o := f.style("a").Opacity; !near(o, 0.2) {
		t.Errorf("backwards fill during delay: opacity %v, want 0.2", o)
	}
	f.at(1500) // 0.5s into iteration 0: 25% -> between 0.2 and 1
	if o := f.style("a").Opacity; !near(o, 0.6) {
		t.Errorf("opacity at 25%% = %v, want 0.6", o)
	}
	f.at(3500) // iteration 1 (alternate: reversed), local 0.5s -> p = 0.75
	if o := f.style("a").Opacity; !near(o, 0.8) {
		t.Errorf("alternate opacity = %v, want 0.8", o)
	}
	f.at(6000) // finished: forwards fill at the end of iteration 1 (reversed) -> 0%
	if o := f.style("a").Opacity; !near(o, 0.2) {
		t.Errorf("forwards fill after alternate = %v, want 0.2", o)
	}
	if o := f.style("b").Opacity; !near(o, 0.2) {
		t.Errorf("reverse + forwards end value = %v, want 0.2", o)
	}
}

func TestTransition(t *testing.T) {
	f := setup(t, `<style>#a { width: 100px; transition: width 1s linear } #a.wide { width: 300px }</style><div id=a></div>`)
	f.at(0)
	if f.tl.Animated(f.doc.GetElementByID("a")) {
		t.Fatalf("no transition on first style")
	}
	a := f.doc.GetElementByID("a")
	a.SetAttribute("class", "wide")
	if !f.at(100) {
		t.Errorf("starting a transition should report a change")
	}
	if w := f.style("a").Width.Value; !near(w, 100) {
		t.Errorf("width at transition start = %v, want 100", w)
	}
	if got := f.eventTypes(); got != "transitionrun:width transitionstart:width" {
		t.Errorf("events: %q", got)
	}
	f.at(600)
	if w := f.style("a").Width.Value; !near(w, 200) {
		t.Errorf("width halfway = %v, want 200", w)
	}
	f.at(1200)
	if w := f.style("a").Width.Value; !near(w, 300) {
		t.Errorf("width after the transition = %v, want 300", w)
	}
	if !strings.HasSuffix(f.eventTypes(), "transitionend:width") {
		t.Errorf("events: %s", f.eventTypes())
	}
	if f.tl.Running() || f.tl.Animated(a) {
		t.Errorf("transition should be over")
	}
}

func TestTransitionReverseAndCancel(t *testing.T) {
	f := setup(t, `<style>#a { opacity: 1; transition: opacity 1s linear } #a.off { opacity: 0 }</style><div id=a></div>`)
	a := f.doc.GetElementByID("a")
	f.at(0)
	a.SetAttribute("class", "off")
	f.at(0)
	f.at(500)
	if o := f.style("a").Opacity; !near(o, 0.5) {
		t.Fatalf("opacity halfway = %v", o)
	}
	// reverse halfway: the new transition starts at the current value and
	// is shortened to half the duration
	a.SetAttribute("class", "")
	f.at(500)
	if o := f.style("a").Opacity; !near(o, 0.5) {
		t.Errorf("reversed transition start = %v, want 0.5", o)
	}
	f.at(750)
	if o := f.style("a").Opacity; !near(o, 0.75) {
		t.Errorf("reversed transition at 250ms = %v, want 0.75", o)
	}
	if !strings.Contains(f.eventTypes(), "transitioncancel:opacity") {
		t.Errorf("events: %s", f.eventTypes())
	}
	// removing the element cancels the running transition
	f.events = nil
	a.Remove()
	f.at(800)
	if got := f.eventTypes(); got != "transitioncancel:opacity" {
		t.Errorf("events after removal: %q", got)
	}
}

func TestAnimationPausedAndRemoved(t *testing.T) {
	f := setup(t, `<style>@keyframes m { to { margin-top: 100px } } #a { animation: m 1s linear } #a.p { animation-play-state: paused } #a.none { animation: none }</style><div id=a></div>`)
	a := f.doc.GetElementByID("a")
	f.at(0)
	f.at(200)
	a.SetAttribute("class", "p")
	f.at(200)
	f.at(900)
	if mt := f.style("a").MarginTop.Value; !near(mt, 20) {
		t.Errorf("paused animation moved: %v, want 20", mt)
	}
	a.SetAttribute("class", "")
	f.at(1000)
	f.at(1300) // resumed: 200ms + 300ms played
	if mt := f.style("a").MarginTop.Value; !near(mt, 50) {
		t.Errorf("resumed margin-top = %v, want 50", mt)
	}
	a.SetAttribute("class", "none")
	if !f.at(1400) {
		t.Errorf("removing the animation should report a change")
	}
	if mt := f.style("a").MarginTop.Value; mt != 0 {
		t.Errorf("margin-top after animation: none = %v", mt)
	}
	if !strings.HasSuffix(f.eventTypes(), "animationcancel:m") {
		t.Errorf("events: %s", f.eventTypes())
	}
}

func TestAnimationColorAndTransform(t *testing.T) {
	f := setup(t, `<style>@keyframes c { from { color: rgb(0,0,0); transform: translateX(0) } to { color: rgb(200,100,0); transform: translateX(100px) } }
	#a { animation: c 1s linear; }</style><div id=a><span id=s>x</span></div>`)
	f.at(0)
	f.at(500)
	cs := f.style("a")
	if cs.Color.R < 95 || cs.Color.R > 105 {
		t.Errorf("color halfway = %v", cs.Color)
	}
	if len(cs.Transform) == 0 {
		t.Errorf("transform not animated")
	}
}

func TestHostileInputsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<style>@keyframes k { 0% { opacity: 0 } }`)
	b.WriteString(` div { animation: k 1s infinite, k 0s, nope 1s; transition: all 0s, width -1s }</style>`)
	for i := 0; i < 3000; i++ {
		b.WriteString("<div>")
	}
	f := setup(t, b.String())
	for ms := 0; ms < 100; ms += 16 {
		f.at(ms)
	}
	f.tl.Update(nil, nil, 0)
	var nilTL *Timeline
	nilTL.Update(f.doc, f.r, 0)
	_ = nilTL.Apply(nil, nil)
}
