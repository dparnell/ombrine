// Package anim runs CSS transitions and CSS animations (@keyframes) for a
// document. A Timeline is advanced once per frame with Update; it compares
// the base (un-animated) computed styles with those of the previous frame
// to start transitions, tracks animation-name lists to start and stop
// animations, and produces animated style overrides that the style
// resolver applies through Apply. See README.md for the integration
// contract with the engine and style packages.
package anim

import (
	"math"
	"reflect"
	"strings"
	"time"

	"browser/css"
	"browser/dom"
	"browser/style"
)

// Event types reported through Timeline.OnEvent.
const (
	AnimationStart     = "animationstart"
	AnimationIteration = "animationiteration"
	AnimationEnd       = "animationend"
	AnimationCancel    = "animationcancel"
	TransitionRun      = "transitionrun"
	TransitionStart    = "transitionstart"
	TransitionEnd      = "transitionend"
	TransitionCancel   = "transitioncancel"
)

// Event is an AnimationEvent or TransitionEvent to dispatch on Target.
// Name is the animationName or the propertyName; ElapsedTime is in seconds
// (as the DOM events report it).
type Event struct {
	Type          string
	Target        *dom.Node
	Name          string
	ElapsedTime   float64
	PseudoElement string // always "" (pseudo-elements are not animated yet)
}

// Limits that keep Update bounded on hostile documents.
const (
	maxElements      = 200000 // elements visited per Update
	maxAnimsPerElem  = 32
	maxTransPerElem  = 128
	maxKeyframes     = 256
	maxDepth         = 4096
	maxAllProperties = 512
)

// Timeline holds the animation state of one document.
type Timeline struct {
	// OnEvent, if set, receives animation and transition events during
	// Update. It must not run script synchronously: queue a task instead.
	OnEvent func(Event)

	elems   map[*dom.Node]*elemState
	prev    map[*dom.Node]*css.ComputedStyle // base styles of the previous Update
	now     time.Duration
	gen     uint64
	running bool
	allProp []string
}

// New returns an empty timeline.
func New() *Timeline {
	return &Timeline{elems: map[*dom.Node]*elemState{}, prev: map[*dom.Node]*css.ComputedStyle{}}
}

type elemState struct {
	anims []*animation
	trans []*transition

	// effect: the animated longhands and a style holding their values
	props    []string
	animated *css.ComputedStyle

	// identity of the last Apply call (base -> override) so that Update
	// can find the base style behind an overridden one
	hookBase, hookOut *css.ComputedStyle

	seen uint64
}

type phase uint8

const (
	phaseIdle phase = iota // not started (before phase, no events yet)
	phaseActive
	phaseDone
)

type animation struct {
	name     string
	rule     *css.KeyframesRule
	start    time.Duration // timeline time of creation
	paused   bool
	pausedAt float64 // elapsed seconds when paused
	offset   float64 // seconds subtracted from elapsed (accumulated pauses)

	dur, delay, iters float64
	dir               css.AnimationDirection
	fill              css.AnimationFillMode
	tf                css.TimingFunction

	ph       phase
	lastIter int

	kfBase   *css.ComputedStyle
	kfStyles []*css.ComputedStyle
	kfList   []css.KeyframeEntry
}

type transition struct {
	prop       string
	from, to   *css.ComputedStyle // styles holding the end point values of prop
	start      time.Duration      // timeline time of creation
	delay, dur float64
	tf         css.TimingFunction
	ph         phase
	// reversing support (CSS Transitions §3.1)
	revStart  *css.ComputedStyle
	revFactor float64
}

// Running reports whether an animation or transition still progresses
// (the engine should schedule another frame).
func (tl *Timeline) Running() bool { return tl != nil && tl.running }

// Apply returns the style of n with the current animated values applied
// on top of base, or base itself when n is not animated. Its signature
// matches the requested style.Resolver.Override hook (see README.md).
func (tl *Timeline) Apply(n *dom.Node, base *css.ComputedStyle) *css.ComputedStyle {
	if tl == nil || base == nil || n == nil {
		return base
	}
	st := tl.elems[n]
	if st == nil || len(st.props) == 0 || st.animated == nil {
		return base
	}
	if st.hookBase == base && st.hookOut != nil {
		return st.hookOut
	}
	out := base.Clone()
	for _, p := range st.props {
		css.InterpolateProperty(p, st.animated, st.animated, out, 0)
	}
	st.hookBase, st.hookOut = base, out
	return out
}

// Style returns the animated style of n given its base style (an alias of
// Apply for callers that prefer a lookup).
func (tl *Timeline) Style(n *dom.Node, base *css.ComputedStyle) *css.ComputedStyle {
	return tl.Apply(n, base)
}

// Animated reports whether n currently has animated values.
func (tl *Timeline) Animated(n *dom.Node) bool {
	if tl == nil {
		return false
	}
	st := tl.elems[n]
	return st != nil && len(st.props) > 0
}

// Update advances the timeline to now (the document timeline time, e.g.
// time since navigation start). It starts and cancels transitions and
// animations from the current computed styles of doc's elements, fires
// events and recomputes the animated overrides. It reports whether any
// override changed, in which case the caller must drop its cached styles
// and re-run layout and paint.
func (tl *Timeline) Update(doc *dom.Document, r *style.Resolver, now time.Duration) (changed bool) {
	if tl == nil || doc == nil || r == nil {
		return false
	}
	if tl.elems == nil {
		tl.elems = map[*dom.Node]*elemState{}
	}
	if tl.prev == nil {
		tl.prev = map[*dom.Node]*css.ComputedStyle{}
	}
	if now < tl.now {
		now = tl.now // the timeline never goes backwards
	}
	tl.now = now
	tl.gen++
	tl.running = false

	root := doc.DocumentElement()
	if root == nil {
		return tl.prune()
	}
	type item struct {
		n        *dom.Node
		depth    int
		inherAni bool // an ancestor animates inherited properties
	}
	stack := []item{{root, 0, false}}
	visited := 0
	newPrev := make(map[*dom.Node]*css.ComputedStyle, len(tl.prev))
	for len(stack) > 0 && visited < maxElements {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := it.n
		if n.Type != dom.ElementNode {
			continue
		}
		visited++
		cs := r.Style(n)
		if cs == nil {
			continue
		}
		st := tl.elems[n]
		base := cs
		if st != nil && st.hookOut == cs && st.hookBase != nil {
			base = st.hookBase
		}
		if base.Display == css.DisplayNone {
			continue // animations of the subtree are cancelled by prune
		}
		newPrev[n] = base
		if tl.updateElement(n, st, base, tl.prev[n], r, it.inherAni, &changed) {
			// keep going
		}
		st = tl.elems[n]
		inher := it.inherAni
		if st != nil && len(st.props) > 0 {
			for _, p := range st.props {
				if css.IsInherited(p) {
					inher = true
					break
				}
			}
		}
		if it.depth >= maxDepth {
			continue
		}
		if n.LocalName == "template" && n.IsHTML() {
			continue
		}
		var kids []*dom.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == dom.ElementNode {
				kids = append(kids, c)
			}
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, item{kids[i], it.depth + 1, inher})
		}
	}
	tl.prev = newPrev
	if tl.prune() {
		changed = true
	}
	return changed
}

// prune cancels the animations and transitions of elements that were not
// visited (removed from the document or display: none).
func (tl *Timeline) prune() bool {
	changed := false
	for n, st := range tl.elems {
		if st.seen == tl.gen {
			continue
		}
		for _, a := range st.anims {
			if a.ph == phaseActive {
				tl.emit(AnimationCancel, n, a.name, a.elapsedActive(tl.now))
			}
		}
		for _, t := range st.trans {
			if t.ph != phaseDone {
				tl.emit(TransitionCancel, n, t.prop, t.elapsed(tl.now))
			}
		}
		if len(st.props) > 0 {
			changed = true
		}
		delete(tl.elems, n)
	}
	return changed
}

func (tl *Timeline) emit(typ string, n *dom.Node, name string, elapsed float64) {
	if tl.OnEvent == nil {
		return
	}
	if !(elapsed >= 0) || math.IsInf(elapsed, 0) {
		elapsed = 0
	}
	tl.OnEvent(Event{Type: typ, Target: n, Name: name, ElapsedTime: elapsed})
}

// hasAnimationNames reports whether cs names at least one animation.
func hasAnimationNames(cs *css.ComputedStyle) bool {
	for _, n := range cs.AnimationName {
		if n != "" && n != "none" {
			return true
		}
	}
	return false
}

// hasTransitions reports whether cs declares a transition with a positive
// combined duration.
func hasTransitions(cs *css.ComputedStyle) bool {
	if len(cs.TransitionProperty) == 0 {
		return false
	}
	for i := range cs.TransitionProperty {
		if cs.TransitionProperty[i] == "none" {
			continue
		}
		d := at(cs.TransitionDuration, i)
		dl := at(cs.TransitionDelay, i)
		if d+dl > 0 || d > 0 {
			return true
		}
	}
	return false
}

func at(l []float64, i int) float64 {
	if len(l) == 0 {
		return 0
	}
	v := l[i%len(l)]
	if math.IsNaN(v) {
		return 0
	}
	return v
}

func atTF(l []css.TimingFunction, i int) css.TimingFunction {
	if len(l) == 0 {
		return css.Ease
	}
	return l[i%len(l)]
}

// updateElement processes one element; st may be nil.
func (tl *Timeline) updateElement(n *dom.Node, st *elemState, base, prev *css.ComputedStyle, r *style.Resolver, inherAni bool, changed *bool) bool {
	needs := hasAnimationNames(base) || (st != nil && (len(st.anims) > 0 || len(st.trans) > 0 || len(st.props) > 0))
	transCandidate := prev != nil && prev != base && hasTransitions(base)
	if !needs && !transCandidate {
		return false
	}
	if st == nil {
		st = &elemState{}
		tl.elems[n] = st
	}
	st.seen = tl.gen
	if transCandidate {
		tl.startTransitions(n, st, prev, base, inherAni)
	}
	tl.syncAnimations(n, st, base, r)

	// compose the effect: animations (in name order), then transitions
	oldProps, oldAnimated := st.props, st.animated
	out := base.Clone()
	var props []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			props = append(props, p)
		}
	}
	var parent *css.ComputedStyle
	if pe := n.ParentElement(); pe != nil {
		parent = r.Style(pe)
	}
	for _, a := range st.anims {
		tl.sampleAnimation(n, a, base, parent, r, out, add)
	}
	keep := st.trans[:0]
	for _, t := range st.trans {
		if tl.sampleTransition(n, t, out) {
			add(t.prop)
		}
		if t.ph != phaseDone {
			keep = append(keep, t)
		}
	}
	st.trans = keep
	if len(props) == 0 {
		st.props, st.animated = nil, nil
	} else {
		st.props, st.animated = props, out
	}
	st.hookBase, st.hookOut = nil, nil
	if len(props) > 0 || len(oldProps) > 0 {
		if !sameEffect(oldProps, oldAnimated, props, out) {
			*changed = true
		}
	}
	if len(st.anims) == 0 && len(st.trans) == 0 && len(st.props) == 0 {
		delete(tl.elems, n)
	}
	return true
}

func sameEffect(p1 []string, s1 *css.ComputedStyle, p2 []string, s2 *css.ComputedStyle) bool {
	if len(p1) != len(p2) {
		return false
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			return false
		}
	}
	for _, p := range p1 {
		if s1.GetPropertyValue(p) != s2.GetPropertyValue(p) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// transitions

// expandProps returns the longhands named by a transition-property entry.
func (tl *Timeline) expandProps(name string) []string {
	name = strings.ToLower(name)
	if name == "all" {
		if tl.allProp == nil {
			tl.allProp = css.AnimatableProperties()
			if len(tl.allProp) > maxAllProperties {
				tl.allProp = tl.allProp[:maxAllProperties]
			}
		}
		return tl.allProp
	}
	if css.IsShorthand(name) {
		var out []string
		for _, l := range css.Longhands(name) {
			if css.IsShorthand(l) {
				out = append(out, css.Longhands(l)...)
			} else {
				out = append(out, l)
			}
		}
		return out
	}
	if !css.IsKnownProperty(name) || strings.HasPrefix(name, "--") {
		return nil
	}
	return []string{name}
}

func (tl *Timeline) findTrans(st *elemState, prop string) *transition {
	for _, t := range st.trans {
		if t.prop == prop && t.ph != phaseDone {
			return t
		}
	}
	return nil
}

func (tl *Timeline) startTransitions(n *dom.Node, st *elemState, prev, base *css.ComputedStyle, inherAni bool) {
	if reflect.DeepEqual(*prev, *base) {
		return
	}
	// the transitionable properties of the after-change style
	type spec struct {
		delay, dur float64
		tf         css.TimingFunction
		discrete   bool
	}
	specs := map[string]spec{}
	var order []string
	for i, name := range base.TransitionProperty {
		if name == "none" {
			continue
		}
		s := spec{delay: at(base.TransitionDelay, i), dur: math.Max(0, at(base.TransitionDuration, i)), tf: atTF(base.TransitionTimingFunction, i)}
		if len(base.TransitionBehavior) > 0 {
			s.discrete = base.TransitionBehavior[i%len(base.TransitionBehavior)] == css.TransitionBehaviorAllowDiscrete
		}
		for _, p := range tl.expandProps(name) {
			if _, ok := specs[p]; !ok {
				order = append(order, p)
			}
			specs[p] = s // later entries win
		}
	}
	// running transitions of properties no longer listed are cancelled
	for _, t := range st.trans {
		if _, ok := specs[t.prop]; !ok && t.ph != phaseDone {
			tl.emit(TransitionCancel, n, t.prop, t.elapsed(tl.now))
			t.ph = phaseDone
		}
	}
	for _, p := range order {
		s := specs[p]
		if !s.discrete && !css.IsAnimatable(p) {
			continue
		}
		if inherAni && css.IsInherited(p) {
			continue // the change comes from an ancestor's animation
		}
		after := base.GetPropertyValue(p)
		running := tl.findTrans(st, p)
		var before *css.ComputedStyle
		if running != nil && st.animated != nil {
			before = st.animated // current value of the running transition
		} else {
			before = prev
		}
		bv := before.GetPropertyValue(p)
		if running != nil {
			if running.to.GetPropertyValue(p) == after {
				continue // already heading there
			}
			if s.dur+s.delay <= 0 || bv == after {
				tl.emit(TransitionCancel, n, p, running.elapsed(tl.now))
				running.ph = phaseDone
				continue
			}
		}
		if bv == after || s.dur+s.delay <= 0 || s.dur <= 0 && s.delay <= 0 {
			continue
		}
		if len(st.trans) >= maxTransPerElem {
			break
		}
		t := &transition{prop: p, from: before, to: base, start: tl.now, delay: s.delay, dur: s.dur, tf: s.tf, revStart: before, revFactor: 1}
		if running != nil {
			// reversing a running transition shortens it (§3.1)
			if running.revStart != nil && running.revStart.GetPropertyValue(p) == after {
				portion := running.outputProgress(tl.now)
				f := math.Abs(portion*running.revFactor + (1 - running.revFactor))
				f = math.Min(1, math.Max(0, f))
				t.revFactor = f
				t.revStart = running.to
				t.dur *= f
				if t.delay < 0 {
					t.delay *= f
				}
			}
			tl.emit(TransitionCancel, n, p, running.elapsed(tl.now))
			running.ph = phaseDone
		}
		st.trans = append(st.trans, t)
		tl.emit(TransitionRun, n, p, 0)
	}
}

func (t *transition) elapsed(now time.Duration) float64 {
	e := (now - t.start).Seconds() - t.delay
	return math.Min(math.Max(e, 0), t.dur)
}

// outputProgress is the eased progress at now.
func (t *transition) outputProgress(now time.Duration) float64 {
	if t.dur <= 0 {
		return 1
	}
	x := ((now - t.start).Seconds() - t.delay) / t.dur
	x = math.Min(1, math.Max(0, x))
	return t.tf.Eval(x)
}

// sampleTransition writes the transition's value into out and reports
// whether it contributes this frame.
func (tl *Timeline) sampleTransition(n *dom.Node, t *transition, out *css.ComputedStyle) bool {
	if t.ph == phaseDone {
		return false
	}
	local := (tl.now - t.start).Seconds() - t.delay
	if local < 0 {
		// delay phase: the start value applies
		css.InterpolateProperty(t.prop, t.from, t.to, out, 0)
		tl.running = true
		return true
	}
	if t.ph == phaseIdle {
		t.ph = phaseActive
		tl.emit(TransitionStart, n, t.prop, math.Max(0, -t.delay))
	}
	if local >= t.dur {
		t.ph = phaseDone
		tl.emit(TransitionEnd, n, t.prop, t.dur)
		return false
	}
	css.InterpolateProperty(t.prop, t.from, t.to, out, t.tf.Eval(local/t.dur))
	tl.running = true
	return true
}

// ---------------------------------------------------------------------------
// animations

func (tl *Timeline) syncAnimations(n *dom.Node, st *elemState, base *css.ComputedStyle, r *style.Resolver) {
	names := base.AnimationName
	old := st.anims
	used := make([]bool, len(old))
	var next []*animation
	for i, name := range names {
		if i >= maxAnimsPerElem {
			break
		}
		if name == "" || name == "none" {
			continue
		}
		var a *animation
		for j, o := range old {
			if !used[j] && o.name == name {
				used[j] = true
				a = o
				break
			}
		}
		if a == nil {
			rule := r.Engine.Keyframes(name)
			if rule == nil {
				continue
			}
			a = &animation{name: name, rule: rule, start: tl.now, lastIter: 0}
		} else if rule := r.Engine.Keyframes(name); rule != nil && rule != a.rule {
			a.rule, a.kfBase = rule, nil // @keyframes changed
		}
		a.dur = math.Max(0, at(base.AnimationDuration, i))
		a.delay = at(base.AnimationDelay, i)
		a.iters = 1
		if len(base.AnimationIterationCount) > 0 {
			a.iters = base.AnimationIterationCount[i%len(base.AnimationIterationCount)]
			if !(a.iters >= 0) {
				a.iters = 1
			}
		}
		if len(base.AnimationDirection) > 0 {
			a.dir = base.AnimationDirection[i%len(base.AnimationDirection)]
		}
		if len(base.AnimationFillMode) > 0 {
			a.fill = base.AnimationFillMode[i%len(base.AnimationFillMode)]
		}
		a.tf = atTF(base.AnimationTimingFunction, i)
		paused := false
		if len(base.AnimationPlayState) > 0 {
			paused = base.AnimationPlayState[i%len(base.AnimationPlayState)] == css.AnimationPlayStatePaused
		}
		el := a.rawElapsed(tl.now)
		switch {
		case paused && !a.paused:
			a.paused, a.pausedAt = true, el
		case !paused && a.paused:
			a.paused = false
			a.offset += el - a.pausedAt
		}
		next = append(next, a)
	}
	for j, o := range old {
		if !used[j] && o.ph == phaseActive {
			tl.emit(AnimationCancel, n, o.name, o.elapsedActive(tl.now))
		}
	}
	st.anims = next
}

// rawElapsed is the time since the animation was created, without pauses.
func (a *animation) rawElapsed(now time.Duration) float64 {
	return (now - a.start).Seconds() - a.offset
}

func (a *animation) elapsed(now time.Duration) float64 {
	if a.paused {
		return a.pausedAt
	}
	return a.rawElapsed(now)
}

func (a *animation) activeDuration() float64 {
	if a.iters == 0 || a.dur == 0 {
		return 0
	}
	if math.IsInf(a.iters, 1) {
		return math.Inf(1)
	}
	return a.dur * a.iters
}

// elapsedActive is the elapsed time in the active phase (event elapsedTime).
func (a *animation) elapsedActive(now time.Duration) float64 {
	return math.Min(math.Max(a.elapsed(now)-a.delay, 0), a.activeDuration())
}

// sampleAnimation fires the animation's events and writes its values into
// out. add records each animated longhand.
func (tl *Timeline) sampleAnimation(n *dom.Node, a *animation, base, parent *css.ComputedStyle, r *style.Resolver, out *css.ComputedStyle, add func(string)) {
	local := a.elapsed(tl.now) - a.delay
	ad := a.activeDuration()
	var iter int
	var p float64
	apply := false
	switch {
	case local < 0:
		if a.fill == css.AnimationFillModeBackwards || a.fill == css.AnimationFillModeBoth {
			apply, iter, p = true, 0, 0
		}
		if !a.paused {
			tl.running = true
		}
	case local >= ad:
		if a.ph != phaseActive && a.ph != phaseDone {
			tl.emit(AnimationStart, n, a.name, math.Max(0, math.Min(-a.delay, ad)))
		}
		if a.ph != phaseDone {
			a.ph = phaseDone
			tl.emit(AnimationEnd, n, a.name, ad)
		}
		if a.fill == css.AnimationFillModeForwards || a.fill == css.AnimationFillModeBoth {
			apply = true
			if a.dur == 0 || a.iters == 0 {
				iter, p = int(math.Max(0, math.Ceil(a.iters)-1)), 1
				if a.iters == 0 {
					iter, p = 0, 0
				}
			} else {
				it := math.Ceil(a.iters) - 1
				iter = int(math.Max(0, math.Min(it, 1e9)))
				p = a.iters - float64(iter)
				if p == 0 {
					p = 1
				}
			}
		}
	default:
		if a.ph == phaseIdle {
			a.ph = phaseActive
			tl.emit(AnimationStart, n, a.name, math.Max(0, -a.delay))
			a.lastIter = int(math.Min(math.Floor(local/a.dur), 1e9))
		}
		if a.ph == phaseDone {
			// restarted by a style change that moved it back (e.g. a longer
			// duration); treat as active again without new events
			a.ph = phaseActive
		}
		f := math.Min(math.Floor(local/a.dur), 1e9)
		iter = int(f)
		p = local/a.dur - f
		if iter > a.lastIter {
			a.lastIter = iter
			tl.emit(AnimationIteration, n, a.name, float64(iter)*a.dur)
		}
		apply = true
		if !a.paused {
			tl.running = true
		}
	}
	if !apply {
		return
	}
	// directed progress
	rev := false
	switch a.dir {
	case css.AnimationDirectionReverse:
		rev = true
	case css.AnimationDirectionAlternate:
		rev = iter%2 == 1
	case css.AnimationDirectionAlternateReverse:
		rev = iter%2 == 0
	}
	if rev {
		p = 1 - p
	}
	tl.applyKeyframes(a, base, parent, r, p, out, add)
}

// applyKeyframes interpolates every property of a's keyframes at directed
// progress p into out.
func (tl *Timeline) applyKeyframes(a *animation, base, parent *css.ComputedStyle, r *style.Resolver, p float64, out *css.ComputedStyle, add func(string)) {
	if a.rule == nil {
		return
	}
	if a.kfBase != base || a.kfStyles == nil {
		a.kfList = a.rule.Sorted()
		if len(a.kfList) > maxKeyframes {
			a.kfList = a.kfList[:maxKeyframes]
		}
		a.kfStyles = make([]*css.ComputedStyle, len(a.kfList))
		for i, e := range a.kfList {
			a.kfStyles[i] = r.Engine.ApplyKeyframe(base, parent, e.Keyframe)
		}
		a.kfBase = base
	}
	type stop struct {
		off float64
		cs  *css.ComputedStyle
		kf  *css.Keyframe
	}
	// properties and their keyframes
	props := map[string][]stop{}
	var order []string
	for i, e := range a.kfList {
		for _, name := range e.Keyframe.Properties() {
			if strings.HasPrefix(name, "animation") || strings.HasPrefix(name, "transition") || strings.HasPrefix(name, "--") {
				continue
			}
			if ph := css.LogicalToPhysical(name, base.WritingMode, base.Direction); ph != "" {
				name = ph
			}
			if _, ok := props[name]; !ok {
				order = append(order, name)
			}
			props[name] = append(props[name], stop{e.Offset, a.kfStyles[i], e.Keyframe})
		}
	}
	for _, name := range order {
		stops := props[name]
		if stops[0].off > 0 {
			stops = append([]stop{{0, base, nil}}, stops...)
		}
		if stops[len(stops)-1].off < 1 {
			stops = append(stops, stop{1, base, nil})
		}
		// the segment containing p
		i := 0
		for i+1 < len(stops)-1 && p >= stops[i+1].off {
			i++
		}
		s0, s1 := stops[i], stops[i+1]
		if p >= 1 {
			// end of the animation: the last keyframe at offset 1
			s0, s1 = stops[len(stops)-2], stops[len(stops)-1]
		}
		var local float64
		if s1.off > s0.off {
			local = (p - s0.off) / (s1.off - s0.off)
		} else {
			local = 1
		}
		local = math.Min(1, math.Max(0, local))
		tf := a.tf
		if s0.kf != nil {
			if k, ok := s0.kf.TimingFunction(); ok {
				tf = k
			}
		}
		css.InterpolateProperty(name, s0.cs, s1.cs, out, tf.Eval(local))
		add(name)
	}
}
