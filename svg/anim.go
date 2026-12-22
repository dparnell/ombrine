package svg

import (
	"errors"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"sync"

	"browser/dom"
	"browser/internal/geom"
)

// SMIL animation (SVG 1.1 §19 / SVG Animations 2): <animate>, <set>,
// <animateTransform>, <animateMotion> (and the deprecated <animateColor>,
// handled like <animate>).
//
// A Timeline holds the timing state of one document. Update(doc, now)
// advances it to clock time now and computes a snapshot of the animated
// values; rendering (Render, HitTest, RenderDocumentAt) uses the snapshot
// instead of the base attribute/property values. The DOM is never
// modified. See README.md for the engine/webapi integration contract.

// Limits.
var (
	// MaxAnimations bounds the animation elements of a document; further
	// ones are ignored.
	MaxAnimations = 4096
	// MaxAnimChainDepth bounds the propagation depth of syncbase/event
	// dependencies (a.begin → b.begin → c.end ...).
	MaxAnimChainDepth = 32
	// MaxAnimSteps bounds interval transitions processed per Update (long
	// seeks over fast-repeating syncbase loops stop early and continue on
	// the next Update).
	MaxAnimSteps = 50000
	// MaxInstanceTimes bounds the begin/end instance time lists.
	MaxInstanceTimes = 256
	// MaxAnimScanNodes bounds the DOM walk that discovers animation
	// elements.
	MaxAnimScanNodes = 1 << 20
	// MaxPendingEvents bounds undelivered animation events.
	MaxPendingEvents = 1024
	// MaxAnimPropagation bounds instance-time propagations (syncbase and
	// event reactions) per Update/Trigger/DOM call, so crafted dependency
	// graphs cannot cause exponential work.
	MaxAnimPropagation = 200000
)

type animKind uint8

const (
	akAnimate animKind = iota
	akSet
	akTransform
	akMotion
)

type calcMode uint8

const (
	cmLinear calcMode = iota
	cmDiscrete
	cmPaced
	cmSpline
)

const (
	restartAlways uint8 = iota
	restartWhenNotActive
	restartNever
)

// motionKey is the snapshot key of animateMotion layers.
const motionKey = "\x00motion"

type interval struct {
	b, e float64
	id   int
}

// inst is a begin or end instance time.
type inst struct {
	t    float64
	src  *anim // syncbase source (nil: static/event/DOM call)
	iv   int   // source interval id
	spec int   // index into the begin/end list
}

// dep records that anim a lists the owner as syncbase in spec (begin or
// end list).
type dep struct {
	a     *anim
	isEnd bool
	spec  int
}

// listener is an event-based begin/end condition.
type listener struct {
	a     *anim
	isEnd bool
	spec  int
}

type listenKey struct {
	n     *dom.Node
	event string
}

// animVals is the immutable value part of an animation (shared with
// snapshots, which may be read by a renderer on another goroutine).
type animVals struct {
	kind       animKind
	attr       string
	vclass     valueClass
	calc       calcMode
	vals       []aval
	isTo, isBy bool
	additive   bool
	accumulate bool
	keyTimes   []float64
	keySplines [][4]float64
	ttype      string // animateTransform type
	setVal     string
	dur        float64
	// animateMotion
	motion        *motionPath
	rotate        float64 // radians
	rotateAuto    bool
	rotateReverse bool
	keyPoints     []float64
	order         int
}

// anim is one animation element with its timing state.
type anim struct {
	el, target *dom.Node
	attr       string // snapshot key
	css        bool
	timingSig  string
	valueSig   string
	order      int
	vals       *animVals
	err        bool

	begins, ends []timeSpec
	dur          float64
	repCount     float64 // 0 = unspecified
	repDur       float64 // 0 = unspecified
	minD, maxD   float64
	freeze       bool
	restart      uint8

	beginInst, endInst []inst
	cur                interval
	hasCur, active     bool
	prev               interval
	hasPrev            bool
	ivSeq              int
	lastIter           int
	deps               []dep
	scc                int // strongly connected component id (syncbase graph)
	cyclic             bool
	nextT              float64
	nextKind           uint8 // 0 none, 1 begin, 2 end, 3 restart
	dirty              bool
	seeded             bool
}

// AnimationEvent is a beginEvent, endEvent or repeatEvent the engine
// should dispatch (as a non-bubbling TimeEvent) at Target.
type AnimationEvent struct {
	Target *dom.Node
	Type   string  // "beginEvent", "endEvent", "repeatEvent"
	Time   float64 // document time (seconds)
	Detail int     // repeat iteration for repeatEvent
}

// Timeline is the SMIL animation state of one document. Times passed in
// (now) are seconds on any monotonic clock chosen by the caller; the
// document timeline starts (document time 0) at the first Update.
// Methods are safe for concurrent use.
type Timeline struct {
	mu        sync.Mutex
	doc       *dom.Document
	version   uint64
	built     bool
	anims     []*anim
	byEl      map[*dom.Node]*anim
	listeners map[listenKey][]listener
	started   bool
	origin    float64
	paused    bool
	pausedAt  float64
	docTime   float64
	lastNow   float64
	snap      *animSnap
	snapSig   uint64
	events    []AnimationEvent
	overload  bool
	cycles    int
	budget    int // remaining propagations in the current operation
}

// NewTimeline returns an empty timeline; it binds to a document on the
// first Update.
func NewTimeline() *Timeline { return &Timeline{} }

// ErrNotAnimation is returned for elements that are not (valid) animation
// elements of the timeline's document.
var ErrNotAnimation = errors.New("InvalidStateError")

func isAnimElement(n *dom.Node) bool {
	if n == nil || n.Type != dom.ElementNode || n.Namespace != dom.NamespaceSVG {
		return false
	}
	switch n.LocalName {
	case "animate", "set", "animateTransform", "animateMotion", "animateColor":
		return true
	}
	return false
}

// HasAnimations reports whether doc contains SMIL animation elements.
func HasAnimations(doc *dom.Document) bool {
	if doc == nil {
		return false
	}
	found := false
	n := 0
	doc.Walk(func(x *dom.Node) bool {
		n++
		if found || n > MaxAnimScanNodes {
			return false
		}
		if isAnimElement(x) {
			found = true
			return false
		}
		return true
	})
	return found
}

// toDoc converts a clock time to document time (lock held).
func (tl *Timeline) toDoc(now float64) float64 {
	if !tl.started {
		return 0
	}
	if tl.paused {
		return tl.pausedAt
	}
	t := now - tl.origin
	if !finite(t) {
		return tl.docTime
	}
	return t
}

// Update advances the timeline to clock time now, (re)discovering
// animation elements when the document changed, and computes the animated
// values used by rendering. changed reports whether any animated value
// (or the set of animations) differs from the previous Update.
func (tl *Timeline) Update(doc *dom.Document, now float64) (changed bool) {
	if tl == nil || doc == nil {
		return false
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if !finite(now) {
		now = tl.lastNow
	}
	tl.lastNow = now
	tl.budget = MaxAnimPropagation
	if !tl.started {
		tl.started = true
		tl.origin = now
	}
	structural := tl.sync(doc)
	t := tl.toDoc(now)
	if t < tl.docTime-1e-9 {
		// The clock went backwards: replay from the start.
		tl.resetState()
	}
	tl.advance(t)
	snap := tl.buildSnapshot(t)
	tl.snap = snap
	if snap.sig != tl.snapSig || structural {
		tl.snapSig = snap.sig
		return true
	}
	return false
}

// CurrentTime returns the document time at clock time now
// (SVGSVGElement.getCurrentTime()).
func (tl *Timeline) CurrentTime(now float64) float64 {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.toDoc(now)
}

// LastUpdate returns the clock time passed to the latest Update.
func (tl *Timeline) LastUpdate() float64 {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.lastNow
}

// Pause freezes the document time (pauseAnimations()).
func (tl *Timeline) Pause(now float64) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if tl.paused {
		return
	}
	tl.pausedAt = tl.toDoc(now)
	tl.paused = true
}

// Unpause resumes the document time (unpauseAnimations()).
func (tl *Timeline) Unpause(now float64) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if !tl.paused {
		return
	}
	tl.paused = false
	if tl.started {
		tl.origin = now - tl.pausedAt
	}
}

// Paused reports whether the timeline is paused (animationsPaused()).
func (tl *Timeline) Paused() bool {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.paused
}

// SetCurrentTime seeks the document time to t seconds
// (setCurrentTime()). Seeking backwards replays the timeline from 0
// (event-based and beginElement instance times are discarded). The next
// Update applies the new time.
func (tl *Timeline) SetCurrentTime(t, now float64) {
	if !finite(t) {
		return
	}
	if t < 0 {
		t = 0
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if !tl.started {
		tl.started = true
	}
	if t < tl.docTime-1e-9 {
		tl.budget = MaxAnimPropagation
		tl.resetState()
	}
	if tl.paused {
		tl.pausedAt = t
	} else {
		tl.origin = now - t
	}
}

// TakeEvents returns and clears the animation events produced since the
// last call, in time order.
func (tl *Timeline) TakeEvents() []AnimationEvent {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	ev := tl.events
	tl.events = nil
	return ev
}

// Active reports whether any animation is currently active (frames are
// needed while true and not paused).
func (tl *Timeline) Active() bool {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	for _, a := range tl.anims {
		if a.active {
			return true
		}
	}
	return false
}

// NextUpdate returns the clock time at which the animated values may next
// change: now while an animation is active, the next scheduled begin
// otherwise. ok is false when nothing is scheduled (only events or DOM
// calls can start animations) or the timeline is paused.
func (tl *Timeline) NextUpdate(now float64) (float64, bool) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if tl.paused || !tl.started {
		return 0, false
	}
	best := math.Inf(1)
	for _, a := range tl.anims {
		if a.active {
			return now, true
		}
		if a.hasCur && a.cur.b < best {
			best = a.cur.b
		}
	}
	if math.IsInf(best, 1) {
		return 0, false
	}
	t := best + tl.origin
	if t < now {
		t = now
	}
	return t, true
}

// Overloaded reports whether a work limit was hit (animations ignored,
// dependency chains cut or transitions deferred).
func (tl *Timeline) Overloaded() bool {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.overload
}

// SyncbaseCycles returns the number of animations whose syncbase
// dependencies form cycles (such edges only accept instance times moving
// forward in time).
func (tl *Timeline) SyncbaseCycles() int {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.cycles
}

// BeginElement begins the animation element el now (beginElement()),
// subject to its restart attribute.
func (tl *Timeline) BeginElement(el *dom.Node, now float64) error {
	return tl.BeginElementAt(el, 0, now)
}

// BeginElementAt is beginElementAt(offset).
func (tl *Timeline) BeginElementAt(el *dom.Node, offset, now float64) error {
	return tl.domCall(el, offset, now, false)
}

// EndElement ends the animation element el now (endElement()).
func (tl *Timeline) EndElement(el *dom.Node, now float64) error {
	return tl.EndElementAt(el, 0, now)
}

// EndElementAt is endElementAt(offset).
func (tl *Timeline) EndElementAt(el *dom.Node, offset, now float64) error {
	return tl.domCall(el, offset, now, true)
}

func (tl *Timeline) domCall(el *dom.Node, offset, now float64, end bool) error {
	if !finite(offset) {
		offset = 0
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	tl.budget = MaxAnimPropagation
	if el != nil && el.OwnerDocument != nil && el.OwnerDocument == tl.doc {
		tl.sync(el.OwnerDocument)
	}
	a := tl.byEl[el]
	if a == nil {
		return ErrNotAnimation
	}
	t := tl.toDoc(now) + offset
	tl.addInst(a, end, inst{t: t, spec: -1}, 0)
	return nil
}

// StartTime returns the begin time of the current interval
// (getStartTime()); ok is false when there is none (InvalidStateError).
func (tl *Timeline) StartTime(el *dom.Node) (float64, bool) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	a := tl.byEl[el]
	if a == nil {
		return 0, false
	}
	if a.hasCur {
		return a.cur.b, true
	}
	if a.hasPrev {
		return a.prev.b, true
	}
	return 0, false
}

// SimpleDuration returns the simple duration (getSimpleDuration()); ok is
// false when it is indefinite (NotSupportedError).
func (tl *Timeline) SimpleDuration(el *dom.Node) (float64, bool) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	a := tl.byEl[el]
	if a == nil || math.IsInf(a.dur, 1) {
		return 0, false
	}
	return a.dur, true
}

// bubbles reports whether a DOM event type bubbles (for event-based
// timing on ancestors of the event target).
func bubbles(ev string) bool {
	switch ev {
	case "click", "dblclick", "mousedown", "mouseup", "mouseover", "mouseout", "mousemove",
		"pointerdown", "pointerup", "pointerover", "pointerout", "pointermove",
		"keydown", "keyup", "keypress", "focusin", "focusout", "wheel", "input", "change",
		"touchstart", "touchend", "touchmove", "contextmenu", "auxclick":
		return true
	}
	return false
}

// Trigger records a DOM event of type eventType dispatched at target at
// clock time now, resolving event-based begin/end conditions (e.g.
// begin="click", begin="button.mouseover+1s") on target and, for
// bubbling events, its ancestors. Call it once per dispatched event; the
// effect is applied by the next Update.
func (tl *Timeline) Trigger(target *dom.Node, eventType string, now float64) {
	if tl == nil || target == nil {
		return
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	tl.budget = MaxAnimPropagation
	if target.OwnerDocument != nil && target.OwnerDocument == tl.doc {
		tl.sync(target.OwnerDocument)
	}
	if len(tl.listeners) == 0 {
		return
	}
	t := tl.toDoc(now)
	ev := canonicalEvent(eventType)
	b := bubbles(ev)
	depth := 0
	for x := target; x != nil; x = x.Parent {
		tl.fire(x, ev, t, 0)
		if !b {
			break
		}
		if depth++; depth > 4096 {
			break
		}
	}
}

// TriggerAccessKey resolves accessKey(c) conditions for a key press.
func (tl *Timeline) TriggerAccessKey(key string, now float64) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	tl.budget = MaxAnimPropagation
	t := tl.toDoc(now)
	for _, a := range tl.anims {
		for i, s := range a.begins {
			if s.kind == tsAccessKey && s.event == key {
				tl.addInst(a, false, inst{t: t + s.off, spec: i}, 0)
			}
		}
		for i, s := range a.ends {
			if s.kind == tsAccessKey && s.event == key {
				tl.addInst(a, true, inst{t: t + s.off, spec: i}, 0)
			}
		}
	}
}

// fire resolves listeners on (n, ev) at document time t (lock held).
func (tl *Timeline) fire(n *dom.Node, ev string, t float64, depth int) {
	for _, l := range tl.listeners[listenKey{n, ev}] {
		specs := l.a.begins
		if l.isEnd {
			specs = l.a.ends
		}
		if l.spec >= len(specs) {
			continue
		}
		tl.addInst(l.a, l.isEnd, inst{t: t + specs[l.spec].off, spec: l.spec}, depth)
	}
}

func (tl *Timeline) emit(a *anim, typ string, t float64, detail int) {
	if len(tl.events) < MaxPendingEvents {
		tl.events = append(tl.events, AnimationEvent{Target: a.el, Type: typ, Time: t, Detail: detail})
	} else {
		tl.overload = true
	}
}

// ---------------------------------------------------------------------------
// Discovery and parsing

// sync rebuilds the animation list when the document changed (lock held).
// It reports whether the set of animations changed.
func (tl *Timeline) sync(doc *dom.Document) bool {
	if doc != tl.doc {
		tl.doc = doc
		tl.anims = nil
		tl.byEl = nil
		tl.built = false
	}
	if tl.built && doc.Version == tl.version {
		return false
	}
	tl.built = true
	tl.version = doc.Version
	old := tl.byEl
	var anims []*anim
	byEl := map[*dom.Node]*anim{}
	visited := 0
	changed := false
	doc.Walk(func(x *dom.Node) bool {
		visited++
		if visited > MaxAnimScanNodes {
			tl.overload = true
			return false
		}
		if !isAnimElement(x) {
			return true
		}
		if len(anims) >= MaxAnimations {
			tl.overload = true
			return false
		}
		ts, vs := animSignatures(x)
		target := animTarget(doc, x)
		a := old[x]
		switch {
		case a != nil && a.timingSig == ts && a.target == target:
			if a.valueSig != vs {
				a.valueSig = vs
				tl.parseValues(a)
				changed = true
			}
		default:
			a = &anim{el: x, target: target, timingSig: ts, valueSig: vs}
			tl.parseTiming(a)
			tl.parseValues(a)
			a.dirty = true
			changed = true
		}
		a.order = len(anims)
		if a.vals != nil {
			a.vals.order = a.order
		}
		anims = append(anims, a)
		byEl[x] = a
		return true
	})
	if len(anims) != len(tl.anims) {
		changed = true
	}
	tl.anims = anims
	tl.byEl = byEl
	// Drop instance times whose syncbase source disappeared or was reset.
	for _, a := range anims {
		a.beginInst = filterInst(a.beginInst, byEl)
		a.endInst = filterInst(a.endInst, byEl)
	}
	tl.link(doc)
	// Fresh animations get their first interval.
	for _, a := range anims {
		if !a.seeded {
			tl.seedStatic(a)
			tl.recompute(a, 0)
		}
	}
	return changed
}

func filterInst(l []inst, live map[*dom.Node]*anim) []inst {
	out := l[:0]
	for _, i := range l {
		if i.src != nil && live[i.src.el] != i.src {
			continue
		}
		out = append(out, i)
	}
	return out
}

// animSignatures returns strings identifying the timing and value
// attributes of an animation element (to detect changes).
func animSignatures(x *dom.Node) (timing, value string) {
	var tb, vb strings.Builder
	for _, a := range x.Attrs {
		switch a.Name {
		case "begin", "end", "dur", "repeatCount", "repeatDur", "min", "max", "restart", "fill", "attributeName", "attributeType":
			tb.WriteString(a.Name)
			tb.WriteByte('=')
			tb.WriteString(a.Value)
			tb.WriteByte(0)
		case "id":
		default:
			vb.WriteString(a.Namespace)
			vb.WriteByte(':')
			vb.WriteString(a.Name)
			vb.WriteByte('=')
			vb.WriteString(a.Value)
			vb.WriteByte(0)
		}
	}
	if x.LocalName == "animateMotion" {
		if mp := mpathTarget(x); mp != nil {
			vb.WriteString("\x01d=")
			vb.WriteString(mp.GetAttr("d"))
		}
	}
	return tb.String(), vb.String()
}

// animTarget returns the target element: href (same document) or parent.
func animTarget(doc *dom.Document, x *dom.Node) *dom.Node {
	if h, ok := href(x); ok {
		h = strings.TrimSpace(h)
		if strings.HasPrefix(h, "#") && len(h) > 1 {
			return doc.GetElementByID(unescapeID(h[1:]))
		}
		return nil
	}
	p := x.ParentElement()
	return p
}

func mpathTarget(x *dom.Node) *dom.Node {
	for c := x.FirstChild; c != nil; c = c.NextSibling {
		if isSVG(c, "mpath") {
			h, ok := href(c)
			if !ok {
				return nil
			}
			h = strings.TrimSpace(h)
			if !strings.HasPrefix(h, "#") || x.OwnerDocument == nil {
				return nil
			}
			t := x.OwnerDocument.GetElementByID(unescapeID(h[1:]))
			if isSVG(t, "path") {
				return t
			}
			return nil
		}
	}
	return nil
}

// parseTiming parses timing attributes and resets the timing state.
func (tl *Timeline) parseTiming(a *anim) {
	x := a.el
	a.err = false
	a.beginInst, a.endInst = nil, nil
	a.hasCur, a.active, a.hasPrev = false, false, false
	a.lastIter = 0
	a.seeded = false
	a.begins, a.ends = nil, nil
	if s, ok := x.GetAttribute("begin"); ok {
		if l, ok := parseTimeList(s); ok {
			a.begins = l
		} else {
			// An invalid begin list disables the element (browsers treat
			// it as begin="indefinite").
			a.begins = []timeSpec{{kind: tsIndefinite}}
		}
	} else {
		a.begins = []timeSpec{{kind: tsOffset}}
	}
	if s, ok := x.GetAttribute("end"); ok {
		if l, ok := parseTimeList(s); ok {
			a.ends = l
		}
	}
	a.dur = math.Inf(1)
	if s, ok := x.GetAttribute("dur"); ok {
		if v, ok := parseDur(s); ok {
			a.dur = v
		}
	}
	a.repCount, a.repDur = 0, 0
	if s, ok := x.GetAttribute("repeatCount"); ok {
		if v, ok := parseRepeatCount(s); ok {
			a.repCount = v
		}
	}
	if s, ok := x.GetAttribute("repeatDur"); ok {
		if v, ok := parseRepeatDur(s); ok {
			a.repDur = v
		}
	}
	a.minD, a.maxD = 0, math.Inf(1)
	if s, ok := x.GetAttribute("min"); ok {
		if v, ok := parseMinMax(s, false); ok {
			a.minD = v
		}
	}
	if s, ok := x.GetAttribute("max"); ok {
		if v, ok := parseMinMax(s, true); ok && v > 0 {
			a.maxD = v
		}
	}
	if a.maxD < a.minD {
		a.minD, a.maxD = 0, math.Inf(1)
	}
	a.freeze = strings.TrimSpace(x.GetAttr("fill")) == "freeze"
	switch strings.TrimSpace(x.GetAttr("restart")) {
	case "whenNotActive":
		a.restart = restartWhenNotActive
	case "never":
		a.restart = restartNever
	default:
		a.restart = restartAlways
	}
	// Target attribute.
	name := strings.TrimSpace(x.GetAttr("attributeName"))
	if i := strings.IndexByte(name, ':'); i >= 0 {
		if name[:i] == "xlink" {
			name = name[i+1:]
		} else {
			name = name[i+1:]
		}
	}
	at := strings.TrimSpace(x.GetAttr("attributeType"))
	switch {
	case x.LocalName == "animateMotion":
		a.attr = motionKey
	case name == "":
		a.err = true
	default:
		a.attr = name
		a.css = at == "CSS" || (at != "XML" && (presentationSet[name] || name == "mask"))
	}
	if a.target == nil {
		a.err = true
	}
}

// parseValues parses the value attributes into a new animVals.
func (tl *Timeline) parseValues(a *anim) {
	x := a.el
	v := &animVals{attr: a.attr, dur: a.dur, order: a.order}
	a.vals = nil
	if a.err {
		return
	}
	switch x.LocalName {
	case "set":
		v.kind = akSet
	case "animateTransform":
		v.kind = akTransform
	case "animateMotion":
		v.kind = akMotion
	default:
		v.kind = akAnimate
	}
	if a.attr == "d" {
		v.vclass = vcPath
	}
	if v.kind == akSet {
		to, ok := x.GetAttribute("to")
		if !ok {
			return
		}
		v.setVal = strings.TrimSpace(to)
		v.calc = cmDiscrete
		a.vals = v
		return
	}
	// calcMode.
	v.calc = cmLinear
	if v.kind == akMotion {
		v.calc = cmPaced
	}
	switch strings.TrimSpace(x.GetAttr("calcMode")) {
	case "discrete":
		v.calc = cmDiscrete
	case "linear":
		v.calc = cmLinear
	case "paced":
		v.calc = cmPaced
	case "spline":
		v.calc = cmSpline
	}
	v.additive = strings.TrimSpace(x.GetAttr("additive")) == "sum"
	v.accumulate = strings.TrimSpace(x.GetAttr("accumulate")) == "sum"
	if v.kind == akTransform {
		v.ttype = strings.TrimSpace(x.GetAttr("type"))
		if v.ttype == "" {
			v.ttype = "translate"
		}
		switch v.ttype {
		case "translate", "scale", "rotate", "skewX", "skewY":
		default:
			return
		}
	}
	parse := func(s string) (aval, bool) {
		if v.kind == akTransform {
			return transformParams(v.ttype, s)
		}
		if v.kind == akMotion {
			return motionPoint(s)
		}
		return parseAval(s, v.vclass), true
	}
	valuesAttr, hasValues := x.GetAttribute("values")
	from, hasFrom := x.GetAttribute("from")
	to, hasTo := x.GetAttribute("to")
	by, hasBy := x.GetAttribute("by")
	var raw []string
	switch {
	case hasValues:
		raw = splitValues(valuesAttr)
		if len(raw) == 0 || (len(raw) == 1 && raw[0] == "") {
			if v.kind != akMotion {
				return
			}
			raw = nil
		}
	case hasFrom && hasTo:
		raw = []string{from, to}
	case hasFrom && hasBy:
		f, ok1 := parse(from)
		b, ok2 := parse(by)
		if !ok1 || !ok2 {
			return
		}
		v.vals = []aval{f, addv(f, b)}
	case hasBy:
		b, ok := parse(by)
		if !ok {
			return
		}
		v.isBy = true
		v.additive = true
		v.vals = []aval{zeroLike(b), b}
	case hasTo:
		t, ok := parse(to)
		if !ok {
			return
		}
		v.isTo = true
		v.vals = []aval{t}
	}
	for _, s := range raw {
		pv, ok := parse(s)
		if !ok {
			return
		}
		v.vals = append(v.vals, pv)
	}
	if v.isTo {
		v.additive, v.accumulate = false, false
	}
	// animateMotion path sources: mpath > path > values/from/to/by.
	if v.kind == akMotion {
		if !tl.parseMotion(a, v) {
			return
		}
	} else if len(v.vals) == 0 {
		return
	}
	// keyTimes / keySplines.
	n := len(v.vals)
	if v.isTo {
		n = 2
	}
	if v.kind == akMotion && v.motion != nil && len(v.vals) == 0 {
		n = len(v.motion.vertex)
	}
	if s, ok := x.GetAttribute("keyTimes"); ok && v.calc != cmPaced {
		kt, ok := parseKeyTimes(s)
		if !ok || !validKeyTimes(kt, v.calc) {
			return
		}
		v.keyTimes = kt
	}
	if v.kind == akMotion {
		if s, ok := x.GetAttribute("keyPoints"); ok {
			kp, ok := parseKeyTimes(s)
			if !ok {
				return
			}
			kt := v.keyTimes
			if kt == nil {
				if s2, ok := x.GetAttribute("keyTimes"); ok {
					kt, _ = parseKeyTimes(s2)
				}
			}
			if len(kt) != len(kp) {
				return
			}
			v.keyTimes = kt
			v.keyPoints = kp
			n = len(kp)
		}
	}
	if v.keyTimes != nil && len(v.keyTimes) != n {
		return
	}
	if v.calc == cmSpline {
		s, ok := x.GetAttribute("keySplines")
		if !ok {
			return
		}
		ks, ok := parseKeySplines(s)
		if !ok || len(ks) != n-1 {
			return
		}
		v.keySplines = ks
	}
	a.vals = v
}

func validKeyTimes(kt []float64, calc calcMode) bool {
	if len(kt) == 0 || kt[0] != 0 {
		return false
	}
	for i := 1; i < len(kt); i++ {
		if kt[i] < kt[i-1] {
			return false
		}
	}
	if calc != cmDiscrete && len(kt) > 1 && kt[len(kt)-1] != 1 {
		return false
	}
	return true
}

// transformParams parses an animateTransform value into a fixed-length
// parameter list for its type.
func transformParams(typ, s string) (aval, bool) {
	l, ok := parseNumberList(strings.TrimSpace(s))
	if !ok || len(l) == 0 {
		return aval{}, false
	}
	var nums []float64
	switch typ {
	case "translate":
		if len(l) > 2 {
			return aval{}, false
		}
		nums = []float64{l[0], 0}
		if len(l) == 2 {
			nums[1] = l[1]
		}
	case "scale":
		if len(l) > 2 {
			return aval{}, false
		}
		nums = []float64{l[0], l[0]}
		if len(l) == 2 {
			nums[1] = l[1]
		}
	case "rotate":
		if len(l) != 1 && len(l) != 3 {
			return aval{}, false
		}
		nums = []float64{l[0], 0, 0}
		if len(l) == 3 {
			nums[1], nums[2] = l[1], l[2]
		}
	default: // skewX, skewY
		if len(l) != 1 {
			return aval{}, false
		}
		nums = []float64{l[0]}
	}
	seps := make([]string, len(nums)+1)
	for i := 1; i < len(nums); i++ {
		seps[i] = " "
	}
	return aval{kind: avNums, nums: nums, seps: seps}, true
}

// transformIdentity is the "from" of a to-animation on a transform.
func transformIdentity(typ string) aval {
	switch typ {
	case "scale":
		v, _ := transformParams(typ, "1 1")
		return v
	case "rotate":
		v, _ := transformParams(typ, "0 0 0")
		return v
	case "translate":
		v, _ := transformParams(typ, "0 0")
		return v
	}
	v, _ := transformParams(typ, "0")
	return v
}

// motionPoint parses an "x,y" motion value.
func motionPoint(s string) (aval, bool) {
	l, ok := parseNumberList(strings.TrimSpace(s))
	if !ok || len(l) != 2 {
		return aval{}, false
	}
	return aval{kind: avNums, nums: []float64{l[0], l[1]}, seps: []string{"", " ", ""}}, true
}

// parseMotion sets up the motion path and rotate of an animateMotion.
func (tl *Timeline) parseMotion(a *anim, v *animVals) bool {
	x := a.el
	switch r := strings.TrimSpace(x.GetAttr("rotate")); r {
	case "auto":
		v.rotateAuto = true
	case "auto-reverse":
		v.rotateAuto, v.rotateReverse = true, true
	case "":
	default:
		deg, ok := parseNumber(r)
		if ok {
			v.rotate = deg * math.Pi / 180
		}
	}
	var pv aval
	ok := false
	if mp := mpathTarget(x); mp != nil {
		pv, ok = parsePathValue(mp.GetAttr("d"))
	} else if mp == nil && hasMpath(x) {
		return false
	} else if d, has := x.GetAttribute("path"); has {
		pv, ok = parsePathValue(d)
		if !ok {
			return false
		}
	}
	if ok {
		v.motion = newMotionPath(pv)
		v.vals = nil
		v.isTo, v.isBy = false, false
		return v.motion != nil
	}
	if len(v.vals) == 0 {
		return false
	}
	pts := make([]geom.Point, 0, len(v.vals)+1)
	if v.isTo {
		pts = append(pts, geom.Point{})
	}
	for _, p := range v.vals {
		pts = append(pts, geom.Pt(p.nums[0], p.nums[1]))
	}
	v.motion = polylineMotion(pts)
	if v.isTo {
		v.isTo = false
	}
	v.vals = nil
	return v.motion != nil
}

func hasMpath(x *dom.Node) bool {
	for c := x.FirstChild; c != nil; c = c.NextSibling {
		if isSVG(c, "mpath") {
			return true
		}
	}
	return false
}

// link resolves syncbase dependencies and event listeners and detects
// syncbase cycles (lock held).
func (tl *Timeline) link(doc *dom.Document) {
	for _, a := range tl.anims {
		a.deps = a.deps[:0]
	}
	tl.listeners = map[listenKey][]listener{}
	byID := func(id string) *dom.Node { return doc.GetElementByID(id) }
	for _, a := range tl.anims {
		for li, list := range [2][]timeSpec{a.begins, a.ends} {
			isEnd := li == 1
			for i, s := range list {
				switch s.kind {
				case tsSyncbase, tsRepeat:
					src := tl.byEl[byID(s.id)]
					if src != nil {
						src.deps = append(src.deps, dep{a: a, isEnd: isEnd, spec: i})
					}
				case tsEvent:
					base := a.target
					if s.id != "" {
						base = byID(s.id)
					}
					if base != nil {
						k := listenKey{base, s.event}
						tl.listeners[k] = append(tl.listeners[k], listener{a: a, isEnd: isEnd, spec: i})
					}
				}
			}
		}
	}
	tl.findCycles()
	// Re-emit syncbase instance times of existing intervals to rebuilt
	// dependents (fresh animations have none yet).
	for _, a := range tl.anims {
		for _, d := range a.deps {
			if !d.a.dirty {
				continue
			}
			if a.hasPrev {
				tl.emitTo(a, d, a.prev, 0)
			}
			if a.hasCur {
				tl.emitTo(a, d, a.cur, 0)
			}
		}
	}
	for _, a := range tl.anims {
		a.dirty = false
	}
}

// findCycles marks animations in strongly connected components of the
// syncbase graph (Tarjan, iterative).
func (tl *Timeline) findCycles() {
	n := len(tl.anims)
	idx := make(map[*anim]int, n)
	for i, a := range tl.anims {
		idx[a] = i
		a.scc = -1
		a.cyclic = false
	}
	index := make([]int, n)
	low := make([]int, n)
	onStack := make([]bool, n)
	for i := range index {
		index[i] = -1
	}
	var stack []int
	counter := 0
	sccID := 0
	type frame struct{ v, e int }
	for root := 0; root < n; root++ {
		if index[root] >= 0 {
			continue
		}
		call := []frame{{root, 0}}
		index[root], low[root] = counter, counter
		counter++
		stack = append(stack, root)
		onStack[root] = true
		for len(call) > 0 {
			f := &call[len(call)-1]
			deps := tl.anims[f.v].deps
			if f.e < len(deps) {
				w := idx[deps[f.e].a]
				f.e++
				if index[w] < 0 {
					index[w], low[w] = counter, counter
					counter++
					stack = append(stack, w)
					onStack[w] = true
					call = append(call, frame{w, 0})
				} else if onStack[w] && index[w] < low[f.v] {
					low[f.v] = index[w]
				}
				continue
			}
			v := f.v
			call = call[:len(call)-1]
			if len(call) > 0 {
				p := call[len(call)-1].v
				if low[v] < low[p] {
					low[p] = low[v]
				}
			}
			if low[v] == index[v] {
				var members []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					members = append(members, w)
					if w == v {
						break
					}
				}
				self := false
				if len(members) == 1 {
					for _, d := range tl.anims[v].deps {
						if d.a == tl.anims[v] {
							self = true
						}
					}
				}
				for _, m := range members {
					tl.anims[m].scc = sccID
					tl.anims[m].cyclic = len(members) > 1 || self
				}
				sccID++
			}
		}
	}
	tl.cycles = 0
	for _, a := range tl.anims {
		if a.cyclic {
			tl.cycles++
		}
	}
}

// seedStatic adds the offset instance times of the begin/end lists.
func (tl *Timeline) seedStatic(a *anim) {
	a.seeded = true
	for i, s := range a.begins {
		if s.kind == tsOffset {
			a.beginInst = insertInst(a.beginInst, inst{t: s.off, spec: i})
		}
	}
	for i, s := range a.ends {
		if s.kind == tsOffset {
			a.endInst = insertInst(a.endInst, inst{t: s.off, spec: i})
		}
	}
}

// insertInst inserts keeping the list sorted by time and bounded.
func insertInst(l []inst, x inst) []inst {
	i := sort.Search(len(l), func(k int) bool { return l[k].t > x.t })
	l = append(l, inst{})
	copy(l[i+1:], l[i:])
	l[i] = x
	if len(l) > MaxInstanceTimes {
		l = l[1:]
	}
	return l
}

// resetState discards all timing state (seek backwards); static instance
// times are re-seeded and syncbase times re-derived.
func (tl *Timeline) resetState() {
	for _, a := range tl.anims {
		a.beginInst, a.endInst = nil, nil
		a.hasCur, a.active, a.hasPrev = false, false, false
		a.ivSeq = 0
		a.lastIter = 0
	}
	tl.docTime = 0
	for _, a := range tl.anims {
		tl.seedStatic(a)
	}
	for _, a := range tl.anims {
		tl.recompute(a, 0)
	}
}

// ---------------------------------------------------------------------------
// Interval computation

func (a *anim) pad() float64 {
	if a.repCount == 0 && a.repDur == 0 {
		return a.dur
	}
	p := math.Inf(1)
	if a.repCount > 0 {
		p = a.repCount * a.dur
		if math.IsNaN(p) {
			p = math.Inf(1)
		}
	}
	if a.repDur > 0 && a.repDur < p {
		p = a.repDur
	}
	return p
}

func (a *anim) clampAD(ad float64) float64 {
	if ad < a.minD {
		ad = a.minD
	}
	if ad > a.maxD {
		ad = a.maxD
	}
	return ad
}

func (a *anim) endUnresolvable() bool {
	for _, s := range a.ends {
		if s.kind != tsOffset {
			return true
		}
	}
	return false
}

// computeEnd returns the end of an interval beginning at b.
func (a *anim) computeEnd(b float64) (float64, bool) {
	pad := a.pad()
	if len(a.ends) == 0 && len(a.endInst) == 0 {
		return b + a.clampAD(pad), true
	}
	for _, e := range a.endInst {
		if e.t > b {
			return b + a.clampAD(math.Min(pad, e.t-b)), true
		}
	}
	if a.endUnresolvable() || len(a.ends) == 0 {
		return b + a.clampAD(pad), true
	}
	return 0, false
}

// computeNext finds the next interval with begin ≥ after (first: the
// first interval of the document, which may begin before 0).
func (a *anim) computeNext(after float64, first bool, excl float64) (interval, bool) {
	if a.err || a.vals == nil {
		return interval{}, false
	}
	if a.restart == restartNever && (a.hasPrev || a.active) {
		return interval{}, false
	}
	beginAfter := after
	if first {
		beginAfter = math.Inf(-1)
	}
	for k := 0; k < 2*MaxInstanceTimes+2; k++ {
		found := false
		var b float64
		for _, bi := range a.beginInst {
			if bi.t >= beginAfter && bi.t != excl {
				b, found = bi.t, true
				break
			}
		}
		if !found {
			return interval{}, false
		}
		e, ok := a.computeEnd(b)
		if !ok {
			return interval{}, false
		}
		if first && e <= 0 && !(b == 0 && e == 0) {
			beginAfter = math.Nextafter(b, math.Inf(1))
			if e > beginAfter {
				beginAfter = e
			}
			continue
		}
		return interval{b: b, e: e}, true
	}
	return interval{}, false
}

// recompute re-derives the pending interval of an inactive animation and
// notifies dependents of changes (lock held).
func (tl *Timeline) recompute(a *anim, depth int) {
	if a.active {
		return
	}
	var iv interval
	var ok bool
	if a.hasPrev {
		excl := math.NaN()
		if a.prev.e == a.prev.b {
			excl = a.prev.b
		}
		iv, ok = a.computeNext(a.prev.e, false, excl)
	} else {
		iv, ok = a.computeNext(0, true, math.NaN())
	}
	if ok == a.hasCur && (!ok || (iv.b == a.cur.b && iv.e == a.cur.e)) {
		a.dirtyNext()
		return
	}
	old, hadOld := a.cur, a.hasCur
	if ok {
		if hadOld && iv.b == old.b {
			iv.id = old.id
		} else {
			a.ivSeq++
			iv.id = a.ivSeq
		}
		a.cur, a.hasCur = iv, true
	} else {
		a.hasCur = false
	}
	a.dirtyNext()
	tl.notify(a, old, hadOld, iv, ok, depth)
}

func (a *anim) dirtyNext() { a.nextKind = 255 }

// notify updates the syncbase instance times derived from a's interval
// (old → new) in dependents.
func (tl *Timeline) notify(a *anim, old interval, hadOld bool, nw interval, hasNew bool, depth int) {
	if len(a.deps) == 0 {
		return
	}
	if depth >= MaxAnimChainDepth {
		tl.overload = true
		return
	}
	for _, d := range a.deps {
		if hadOld {
			removeInst(d, a, old.id)
		}
		if hasNew {
			tl.emitTo(a, d, nw, depth)
		} else if hadOld {
			tl.instChanged(d.a, d.isEnd, depth+1)
		}
	}
}

func removeInst(d dep, src *anim, iv int) {
	l := &d.a.beginInst
	if d.isEnd {
		l = &d.a.endInst
	}
	out := (*l)[:0]
	for _, x := range *l {
		if x.src == src && x.iv == iv && x.spec == d.spec {
			continue
		}
		out = append(out, x)
	}
	*l = out
}

// emitTo adds the instance time(s) that interval iv of src yields for
// dependency d.
func (tl *Timeline) emitTo(src *anim, d dep, iv interval, depth int) {
	specs := d.a.begins
	if d.isEnd {
		specs = d.a.ends
	}
	if d.spec >= len(specs) {
		return
	}
	s := specs[d.spec]
	var t float64
	switch s.kind {
	case tsSyncbase:
		if s.end {
			if math.IsInf(iv.e, 1) {
				tl.instChanged(d.a, d.isEnd, depth+1)
				return
			}
			t = iv.e + s.off
		} else {
			t = iv.b + s.off
		}
	case tsRepeat:
		if math.IsInf(src.dur, 1) || s.repeat <= 0 {
			return
		}
		rt := float64(s.repeat) * src.dur
		if rt >= iv.e-iv.b {
			return
		}
		t = iv.b + rt + s.off
	default:
		return
	}
	if !finite(t) {
		return
	}
	// Cycle guard: inside a syncbase cycle only instance times strictly
	// after the dependent's latest begin are accepted, so a cycle can
	// only move forward in time.
	if src.cyclic && d.a.cyclic && src.scc == d.a.scc && !d.isEnd {
		ref := math.Inf(-1)
		if d.a.hasCur {
			ref = d.a.cur.b
		} else if d.a.hasPrev {
			ref = d.a.prev.b
		}
		if !(t > ref) {
			return
		}
	}
	x := inst{t: t, src: src, iv: iv.id, spec: d.spec}
	if d.isEnd {
		d.a.endInst = insertInst(d.a.endInst, x)
	} else {
		d.a.beginInst = insertInst(d.a.beginInst, x)
	}
	tl.instChanged(d.a, d.isEnd, depth+1)
}

// addInst adds an event/DOM instance time and reacts to it.
func (tl *Timeline) addInst(a *anim, isEnd bool, x inst, depth int) {
	if !finite(x.t) {
		return
	}
	if isEnd {
		a.endInst = insertInst(a.endInst, x)
	} else {
		a.beginInst = insertInst(a.beginInst, x)
	}
	tl.instChanged(a, isEnd, depth)
}

// instChanged reacts to a change of a's instance lists.
func (tl *Timeline) instChanged(a *anim, isEnd bool, depth int) {
	if depth > MaxAnimChainDepth || tl.budget <= 0 {
		tl.overload = true
		return
	}
	tl.budget--
	if !a.active {
		tl.recompute(a, depth)
		return
	}
	a.dirtyNext()
	if !isEnd {
		return
	}
	// An end instance inside the active interval truncates it.
	for _, e := range a.endInst {
		if e.t > a.cur.b {
			ne := a.cur.b + a.clampAD(math.Min(a.pad(), e.t-a.cur.b))
			if ne < a.cur.e {
				old := a.cur
				a.cur.e = ne
				tl.notify(a, old, true, a.cur, true, depth)
			}
			break
		}
	}
}

// next computes the next transition of a (cached).
func (a *anim) next() (float64, uint8) {
	if a.nextKind != 255 {
		return a.nextT, a.nextKind
	}
	a.nextT, a.nextKind = math.Inf(1), 0
	switch {
	case a.active:
		if !math.IsInf(a.cur.e, 1) {
			a.nextT, a.nextKind = a.cur.e, 2
		}
		if a.restart == restartAlways {
			for _, bi := range a.beginInst {
				if bi.t > a.cur.b && bi.t < a.nextT {
					a.nextT, a.nextKind = bi.t, 3
					break
				}
				if bi.t >= a.nextT {
					break
				}
			}
		}
	case a.hasCur:
		a.nextT, a.nextKind = a.cur.b, 1
	}
	return a.nextT, a.nextKind
}

// advance processes all interval transitions up to document time t.
func (tl *Timeline) advance(t float64) {
	n := len(tl.anims)
	steps := MaxAnimSteps
	if n > 0 && steps*n > 50_000_000 {
		steps = 50_000_000 / n
	}
	for _, a := range tl.anims {
		a.dirtyNext()
	}
	for s := 0; ; s++ {
		if s >= steps {
			tl.overload = true
			break
		}
		var best *anim
		bt, bk := math.Inf(1), uint8(0)
		for _, a := range tl.anims {
			at, ak := a.next()
			if ak == 0 || at > t {
				continue
			}
			// Earlier first; at equal times ends before begins, then
			// document order.
			if best == nil || at < bt || (at == bt && endFirst(ak) < endFirst(bk)) {
				best, bt, bk = a, at, ak
			}
		}
		if best == nil {
			break
		}
		tl.transition(best, bt, bk)
	}
	tl.repeats(t)
	if t > tl.docTime {
		tl.docTime = t
	}
}

func endFirst(k uint8) int {
	switch k {
	case 2, 3:
		return 0
	}
	return 1
}

func (tl *Timeline) transition(a *anim, t float64, kind uint8) {
	switch kind {
	case 1: // begin
		a.active = true
		a.lastIter = 0
		a.dirtyNext()
		tl.emit(a, "beginEvent", a.cur.b, 0)
		tl.fire(a.el, "beginEvent", a.cur.b, 1)
	case 2, 3: // end, restart
		tl.repeatsOf(a, t)
		old := a.cur
		if t < a.cur.e {
			a.cur.e = t
			tl.notify(a, old, true, a.cur, true, 0)
		}
		a.active = false
		a.prev, a.hasPrev = a.cur, true
		a.hasCur = false
		a.dirtyNext()
		tl.emit(a, "endEvent", a.prev.e, 0)
		tl.fire(a.el, "endEvent", a.prev.e, 1)
		// Prune instance times that can no longer be used.
		a.beginInst = pruneBefore(a.beginInst, a.prev.e)
		a.endInst = pruneBefore(a.endInst, a.prev.e)
		tl.recompute(a, 0)
	}
}

func pruneBefore(l []inst, t float64) []inst {
	i := 0
	for i < len(l) && l[i].t < t {
		i++
	}
	if i == 0 {
		return l
	}
	return append(l[:0], l[i:]...)
}

// repeats emits repeatEvents for active animations up to t.
func (tl *Timeline) repeats(t float64) {
	for _, a := range tl.anims {
		if a.active {
			tl.repeatsOf(a, t)
		}
	}
}

func (tl *Timeline) repeatsOf(a *anim, t float64) {
	if math.IsInf(a.dur, 1) || !a.active {
		return
	}
	end := math.Min(t, a.cur.e)
	at := end - a.cur.b
	if at <= 0 {
		return
	}
	iter := int(math.Min(math.Floor(at/a.dur), 1e9))
	if end >= a.cur.e && at > 0 && math.Mod(at, a.dur) == 0 {
		iter-- // the end of the last iteration is not a repeat
	}
	if iter <= a.lastIter {
		return
	}
	from := a.lastIter + 1
	if iter-from > 16 {
		from = iter - 16
	}
	for k := from; k <= iter; k++ {
		rt := a.cur.b + float64(k)*a.dur
		tl.emit(a, "repeatEvent", rt, k)
		tl.fire(a.el, "repeatEvent", rt, 1)
	}
	a.lastIter = iter
}

// ---------------------------------------------------------------------------
// Snapshot

// layer is one animation's contribution to a sandwich.
type layer struct {
	v      *animVals
	iter   int
	p      float64 // simple-time progress in [0,1]
	begin  float64
	frozen bool
}

// animSnap holds the animated values at one document time.
type animSnap struct {
	time   float64
	attrs  map[*dom.Node]map[string][]layer // XML attributes (and motion)
	props  map[*dom.Node]map[string][]layer // CSS properties
	sig    uint64
	layout bool // an animated value may affect the size of the root
}

func (tl *Timeline) buildSnapshot(t float64) *animSnap {
	s := &animSnap{time: t, attrs: map[*dom.Node]map[string][]layer{}, props: map[*dom.Node]map[string][]layer{}}
	h := fnv.New64a()
	var buf [8]byte
	put := func(v uint64) {
		for i := range buf {
			buf[i] = byte(v >> (8 * i))
		}
		h.Write(buf[:])
	}
	for _, a := range tl.anims {
		if a.err || a.vals == nil || a.target == nil {
			continue
		}
		var iv interval
		frozen := false
		switch {
		case a.active && t >= a.cur.b:
			iv = a.cur
		case a.hasPrev && a.freeze:
			iv = a.prev
			frozen = true
		default:
			continue
		}
		L := layer{v: a.vals, begin: iv.b, frozen: frozen}
		at := t - iv.b
		if frozen {
			at = iv.e - iv.b
		}
		if at < 0 {
			at = 0
		}
		if d := a.dur; !math.IsInf(d, 1) && d > 0 {
			it := math.Floor(at / d)
			p := (at - it*d) / d
			if frozen && at > 0 && p == 0 {
				it--
				p = 1
			}
			if it > 1e9 {
				it = 1e9
			}
			L.iter, L.p = int(it), p
		}
		m := s.attrs
		if a.css {
			m = s.props
		}
		mm := m[a.target]
		if mm == nil {
			mm = map[string][]layer{}
			m[a.target] = mm
		}
		mm[a.attr] = append(mm[a.attr], L)
		put(uint64(a.order))
		put(uint64(L.iter))
		put(math.Float64bits(L.p))
		if frozen {
			put(1)
		}
		if a.target.LocalName == "svg" {
			switch a.attr {
			case "width", "height", "viewBox", "preserveAspectRatio":
				s.layout = true
			}
		}
	}
	for _, m := range []map[*dom.Node]map[string][]layer{s.attrs, s.props} {
		for _, mm := range m {
			for _, ls := range mm {
				sort.SliceStable(ls, func(i, j int) bool {
					if ls[i].begin != ls[j].begin {
						return ls[i].begin < ls[j].begin
					}
					return ls[i].v.order < ls[j].v.order
				})
			}
		}
	}
	s.sig = h.Sum64()
	return s
}

// AffectsLayout reports whether the latest snapshot animates the size
// attributes (width, height, viewBox, preserveAspectRatio) of an <svg>
// element; the engine should then relayout instead of only repainting.
func (tl *Timeline) AffectsLayout() bool {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.snap != nil && tl.snap.layout
}

func (tl *Timeline) snapshot() *animSnap {
	if tl == nil {
		return nil
	}
	tl.mu.Lock()
	defer tl.mu.Unlock()
	return tl.snap
}

// AnimatedValue returns the animated value of attribute (or CSS property)
// name on element n given its base value, and whether it is animated.
// webapi can use it for SVGAnimatedXxx.animVal.
func (tl *Timeline) AnimatedValue(n *dom.Node, name, base string) (string, bool) {
	s := tl.snapshot()
	if s == nil {
		return "", false
	}
	if ls := s.attrs[n][name]; len(ls) > 0 {
		return evalLayers(ls, base), true
	}
	if ls := s.props[n][name]; len(ls) > 0 {
		return evalLayers(ls, base), true
	}
	return "", false
}

// ---------------------------------------------------------------------------
// Value evaluation

// evalLayers computes the animated value of a sandwich over base.
func evalLayers(ls []layer, base string) string {
	v := base
	for i := range ls {
		v = ls[i].value(v)
	}
	return v
}

// value returns the layer's result given the underlying value u.
func (L *layer) value(u string) string {
	a := L.v
	if a.kind == akSet {
		return a.setVal
	}
	if a.kind == akMotion {
		return u
	}
	vals := a.vals
	if a.isTo {
		var from aval
		if a.kind == akTransform {
			from = transformIdentity(a.ttype)
		} else {
			from = parseAval(u, a.vclass)
		}
		vals = []aval{from, vals[0]}
	}
	if len(vals) == 0 {
		return u
	}
	calc := a.calc
	for i := 1; i < len(vals) && calc != cmDiscrete; i++ {
		if !compatible(vals[0], vals[i]) || !interpolable(vals[i].kind) {
			calc = cmDiscrete
		}
	}
	if math.IsInf(a.dur, 1) && !L.frozen {
		// Indefinite simple duration: the first value holds.
		L2 := *L
		L2.p = 0
		L = &L2
	}
	v := sampleValues(vals, L.p, calc, a.keyTimes, a.keySplines)
	if a.accumulate && L.iter > 0 && interpolable(v.kind) {
		v = addv(scalev(vals[len(vals)-1], float64(L.iter)), v)
	}
	if a.kind == akTransform {
		out := transformString(a.ttype, v)
		if a.additive && !a.isTo && strings.TrimSpace(u) != "" {
			return u + " " + out
		}
		return out
	}
	if a.additive && !a.isTo {
		ub := strings.TrimSpace(u)
		if ub == "" {
			ub = "0"
		}
		uv := parseAval(ub, a.vclass)
		if a.isBy && !compatible(uv, v) {
			return v.String()
		}
		v = addv(uv, v)
	}
	return v.String()
}

func transformString(typ string, v aval) string {
	var b strings.Builder
	b.WriteString(typ)
	b.WriteByte('(')
	for i, n := range v.nums {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(fmtNum(n))
	}
	b.WriteByte(')')
	return b.String()
}

// segmentAt maps progress p to (segment index, local progress) over n
// values (n-1 segments) honoring keyTimes and keySplines.
func segmentAt(p float64, n int, keyTimes []float64, splines [][4]float64, spline bool) (int, float64) {
	if n <= 1 {
		return 0, 0
	}
	var i int
	var t float64
	if keyTimes != nil && len(keyTimes) == n {
		i = n - 2
		for k := 0; k < n-1; k++ {
			if p < keyTimes[k+1] {
				i = k
				break
			}
		}
		w := keyTimes[i+1] - keyTimes[i]
		if w > 0 {
			t = (p - keyTimes[i]) / w
		} else {
			t = 1
		}
	} else {
		f := p * float64(n-1)
		i = int(math.Floor(f))
		if i >= n-1 {
			i = n - 2
		}
		if i < 0 {
			i = 0
		}
		t = f - float64(i)
	}
	t = clamp01(t)
	if spline && i < len(splines) {
		t = bezierEase(splines[i], t)
	}
	return i, t
}

// discreteIndex picks the value index for calcMode="discrete".
func discreteIndex(p float64, n int, keyTimes []float64) int {
	if n <= 1 {
		return 0
	}
	if keyTimes != nil && len(keyTimes) == n {
		i := 0
		for k := 0; k < n; k++ {
			if keyTimes[k] <= p {
				i = k
			}
		}
		return i
	}
	i := int(math.Floor(p * float64(n)))
	if i >= n {
		i = n - 1
	}
	if i < 0 {
		i = 0
	}
	return i
}

func sampleValues(vals []aval, p float64, calc calcMode, keyTimes []float64, splines [][4]float64) aval {
	n := len(vals)
	if n == 1 {
		return vals[0]
	}
	switch calc {
	case cmDiscrete:
		return vals[discreteIndex(p, n, keyTimes)]
	case cmPaced:
		d := make([]float64, n)
		for i := 1; i < n; i++ {
			dd, ok := dist(vals[i-1], vals[i])
			if !ok {
				i, t := segmentAt(p, n, nil, nil, false)
				return lerp(vals[i], vals[i+1], t)
			}
			d[i] = d[i-1] + dd
		}
		total := d[n-1]
		if total <= 0 {
			return vals[0]
		}
		target := p * total
		for i := 1; i < n; i++ {
			if target <= d[i] || i == n-1 {
				w := d[i] - d[i-1]
				t := 1.0
				if w > 0 {
					t = (target - d[i-1]) / w
				}
				return lerp(vals[i-1], vals[i], clamp01(t))
			}
		}
		return vals[n-1]
	}
	i, t := segmentAt(p, n, keyTimes, splines, calc == cmSpline)
	return lerp(vals[i], vals[i+1], t)
}

// bezierEase evaluates a keySplines cubic (0,0)-(x1,y1)-(x2,y2)-(1,1) at x.
func bezierEase(s [4]float64, x float64) float64 {
	x1, y1, x2, y2 := s[0], s[1], s[2], s[3]
	bx := func(t float64) float64 { return 3*(1-t)*(1-t)*t*x1 + 3*(1-t)*t*t*x2 + t*t*t }
	by := func(t float64) float64 { return 3*(1-t)*(1-t)*t*y1 + 3*(1-t)*t*t*y2 + t*t*t }
	lo, hi := 0.0, 1.0
	t := x
	for k := 0; k < 40; k++ {
		v := bx(t)
		if math.Abs(v-x) < 1e-7 {
			break
		}
		if v < x {
			lo = t
		} else {
			hi = t
		}
		t = (lo + hi) / 2
	}
	return by(t)
}

// motionMatrix evaluates the animateMotion sandwich of an element.
func motionMatrix(ls []layer) (geom.Matrix, bool) {
	m := geom.Identity
	any := false
	for i := range ls {
		L := &ls[i]
		a := L.v
		if a.kind != akMotion || a.motion == nil {
			continue
		}
		mp := a.motion
		p := L.p
		if math.IsInf(a.dur, 1) && !L.frozen {
			p = 0
		}
		var d float64
		switch {
		case a.keyPoints != nil:
			n := len(a.keyPoints)
			if a.calc == cmDiscrete {
				d = a.keyPoints[discreteIndex(p, n, a.keyTimes)] * mp.total
			} else {
				k, t := segmentAt(p, n, a.keyTimes, a.keySplines, a.calc == cmSpline)
				if n == 1 {
					d = a.keyPoints[0] * mp.total
				} else {
					d = (a.keyPoints[k] + (a.keyPoints[k+1]-a.keyPoints[k])*t) * mp.total
				}
			}
		case a.calc == cmPaced:
			d = p * mp.total
		case a.calc == cmDiscrete:
			d = mp.vertex[discreteIndex(p, len(mp.vertex), a.keyTimes)]
		default:
			n := len(mp.vertex)
			if n <= 1 {
				d = p * mp.total
			} else {
				k, t := segmentAt(p, n, a.keyTimes, a.keySplines, a.calc == cmSpline)
				d = mp.vertex[k] + (mp.vertex[k+1]-mp.vertex[k])*t
			}
		}
		pt, ang := mp.at(d)
		if a.accumulate && L.iter > 0 {
			end, _ := mp.at(mp.total)
			pt = geom.Pt(pt.X+end.X*float64(L.iter), pt.Y+end.Y*float64(L.iter))
		}
		rot := a.rotate
		if a.rotateAuto {
			rot = ang
			if a.rotateReverse {
				rot += math.Pi
			}
		}
		lm := geom.Translate(clampCoord(pt.X), clampCoord(pt.Y))
		if rot != 0 {
			lm = lm.Mul(geom.Rotate(rot))
		}
		if a.additive && any {
			m = m.Mul(lm)
		} else {
			m = lm
		}
		any = true
	}
	return m, any
}
