package dom

import "reflect"

// EventPhase is Event.eventPhase.
type EventPhase int

const (
	PhaseNone      EventPhase = 0
	PhaseCapturing EventPhase = 1
	PhaseAtTarget  EventPhase = 2
	PhaseBubbling  EventPhase = 3
)

// EventTarget is anything events can be dispatched through: *Node, and the
// webapi Window (which embeds a ListenerList and returns nil from
// ParentTarget).
type EventTarget interface {
	// Listeners returns the target's event listener list.
	Listeners() *ListenerList
	// ParentTarget implements "get the parent" for event path computation.
	ParentTarget(ev *Event) EventTarget
}

// Listener is an event listener registration. Callback is opaque to dom
// (webapi stores JS function or EventListener objects there).
type Listener struct {
	Type     string
	Callback any
	Capture  bool
	Once     bool
	Passive  bool
	// Signal-style removal: set Removed to true to drop the listener.
	Removed bool
	// Owner identifies the script context that added the listener
	// (webapi: its Window), so listeners added by another window run in
	// their own runtime. nil = the dispatching context.
	Owner any
}

// ListenerList is an ordered list of listeners; embed it to make a type an
// event target.
type ListenerList struct {
	list []*Listener
}

// sameCallback compares callbacks without panicking on uncomparable values.
func sameCallback(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

// Add implements "add an event listener": duplicates (same type, callback
// and capture) are ignored. Returns false if not added.
func (l *ListenerList) Add(li *Listener) bool {
	if li == nil || li.Callback == nil {
		return false
	}
	for _, x := range l.list {
		if x.Type == li.Type && x.Capture == li.Capture && sameCallback(x.Callback, li.Callback) {
			return false
		}
	}
	l.list = append(l.list, li)
	return true
}

// Remove implements "remove an event listener".
func (l *ListenerList) Remove(typ string, callback any, capture bool) {
	for i, x := range l.list {
		if x.Type == typ && x.Capture == capture && sameCallback(x.Callback, callback) {
			x.Removed = true
			l.list = append(l.list[:i:i], l.list[i+1:]...)
			return
		}
	}
}

// RemoveListener removes a specific registration.
func (l *ListenerList) RemoveListener(li *Listener) {
	for i, x := range l.list {
		if x == li {
			x.Removed = true
			l.list = append(l.list[:i:i], l.list[i+1:]...)
			return
		}
	}
}

// All returns a snapshot of the listeners.
func (l *ListenerList) All() []*Listener { return append([]*Listener(nil), l.list...) }

// Len returns the number of listeners.
func (l *ListenerList) Len() int { return len(l.list) }

// HasType reports whether a listener for typ exists.
func (l *ListenerList) HasType(typ string) bool {
	for _, x := range l.list {
		if x.Type == typ {
			return true
		}
	}
	return false
}

// Clear removes all listeners.
func (l *ListenerList) Clear() {
	for _, x := range l.list {
		x.Removed = true
	}
	l.list = nil
}

// Listeners implements EventTarget for *Node.
func (n *Node) Listeners() *ListenerList { return &n.rareData().events }

// AddEventListener registers a listener on the node.
func (n *Node) AddEventListener(typ string, l *Listener) {
	l.Type = typ
	n.Listeners().Add(l)
}

// RemoveEventListener removes a listener registration from the node.
func (n *Node) RemoveEventListener(typ string, callback any, capture bool) {
	if n.rare == nil {
		return
	}
	n.Listeners().Remove(typ, callback, capture)
}

// ParentTarget implements "get the parent" for nodes.
func (n *Node) ParentTarget(ev *Event) EventTarget {
	if n.Type == DocumentNode {
		d := n.OwnerDocument
		if ev.Type == "load" || d.Window == nil {
			return nil
		}
		return d.Window
	}
	if n.Parent != nil {
		return n.Parent
	}
	return nil
}

// Event is a DOM event.
type Event struct {
	Type          string
	Target        EventTarget
	CurrentTarget EventTarget
	RelatedTarget EventTarget
	Bubbles       bool
	Cancelable    bool
	Composed      bool
	IsTrusted     bool
	Phase         EventPhase
	TimeStamp     float64

	// Interface is the IDL interface name ("Event", "MouseEvent",
	// "KeyboardEvent", ...); activation behavior runs for MouseEvent "click".
	Interface string
	// Detail carries event-specific data (e.g. a webapi struct with mouse
	// coordinates, CustomEvent detail).
	Detail any

	canceled        bool
	stopPropagation bool
	stopImmediate   bool
	inPassive       bool
	dispatching     bool
	initialized     bool
	path            []EventTarget
}

// NewEvent creates an initialized event.
func NewEvent(typ string, bubbles, cancelable bool) *Event {
	return &Event{Type: typ, Bubbles: bubbles, Cancelable: cancelable, Interface: "Event", initialized: true}
}

// InitEvent implements Event.initEvent (no-op while dispatching).
func (e *Event) InitEvent(typ string, bubbles, cancelable bool) {
	if e.dispatching {
		return
	}
	e.initialized = true
	e.stopPropagation, e.stopImmediate, e.canceled = false, false, false
	e.IsTrusted = false
	e.Target = nil
	e.Type, e.Bubbles, e.Cancelable = typ, bubbles, cancelable
}

// PreventDefault sets the canceled flag if the event is cancelable and not
// inside a passive listener.
func (e *Event) PreventDefault() {
	if e.Cancelable && !e.inPassive {
		e.canceled = true
	}
}

// SetReturnValue implements the legacy returnValue setter.
func (e *Event) SetReturnValue(v bool) {
	if !v {
		e.PreventDefault()
	}
}

// DefaultPrevented reports the canceled flag.
func (e *Event) DefaultPrevented() bool { return e.canceled }

// StopPropagation sets the stop propagation flag.
func (e *Event) StopPropagation() { e.stopPropagation = true }

// StopImmediatePropagation sets both stop flags.
func (e *Event) StopImmediatePropagation() {
	e.stopPropagation = true
	e.stopImmediate = true
}

// PropagationStopped reports the stop propagation flag (cancelBubble).
func (e *Event) PropagationStopped() bool { return e.stopPropagation }

// SetCancelBubble implements the cancelBubble setter.
func (e *Event) SetCancelBubble(v bool) {
	if v {
		e.stopPropagation = true
	}
}

// Dispatching reports whether the event is being dispatched.
func (e *Event) Dispatching() bool { return e.dispatching }

// Initialized reports the initialized flag.
func (e *Event) Initialized() bool { return e.initialized }

// ComposedPath returns the event path during dispatch (empty otherwise).
func (e *Event) ComposedPath() []EventTarget {
	if !e.dispatching {
		return nil
	}
	return append([]EventTarget(nil), e.path...)
}

// InvokeFunc calls a listener's callback; webapi implements it by calling
// the JS function (reporting exceptions itself).
type InvokeFunc func(l *Listener, ev *Event)

// Dispatch dispatches ev at target following the DOM dispatch algorithm:
// the path is target, its ancestors, the document and the document's
// Window (Document.Window, if set and the event is not "load"); capture
// listeners run root-to-target, then bubble listeners target-to-root (only
// at-target if the event doesn't bubble). Returns false if the event was
// canceled. Click activation behavior (checkbox/radio toggling, details
// summary, Document.ActivationHook) is run.
func Dispatch(target *Node, ev *Event, invoke InvokeFunc) bool {
	return DispatchTo(target, ev, invoke)
}

// IsMouseEventInterface reports whether an event with the given
// Interface is a MouseEvent object (MouseEvent or one of its subclasses
// PointerEvent, WheelEvent and DragEvent). Per the DOM dispatch algorithm
// only such "click" events trigger activation behavior; el.click()
// dispatches a PointerEvent.
func IsMouseEventInterface(iface string) bool {
	switch iface {
	case "MouseEvent", "PointerEvent", "WheelEvent", "DragEvent":
		return true
	}
	return false
}

type pathEntry struct {
	t        EventTarget
	isTarget bool
}

const maxEventPath = 1 << 16

// DispatchTo is Dispatch for an arbitrary EventTarget (e.g. the Window).
func DispatchTo(target EventTarget, ev *Event, invoke InvokeFunc) bool {
	if ev.dispatching {
		return !ev.canceled
	}
	ev.dispatching = true
	var path []pathEntry
	path = append(path, pathEntry{target, true})

	isActivation := ev.Type == "click" && IsMouseEventInterface(ev.Interface)
	var activationTarget *Node
	if tn, ok := target.(*Node); ok && isActivation && tn.hasActivationBehavior() {
		activationTarget = tn
	}
	for p := target.ParentTarget(ev); p != nil && len(path) < maxEventPath; p = p.ParentTarget(ev) {
		if pn, ok := p.(*Node); ok && isActivation && activationTarget == nil && pn.hasActivationBehavior() {
			activationTarget = pn
		}
		path = append(path, pathEntry{p, false})
	}
	ev.path = ev.path[:0]
	for _, pe := range path {
		ev.path = append(ev.path, pe.t)
	}

	var preState *activationState
	if activationTarget != nil {
		preState = activationTarget.legacyPreActivation()
	}

	ev.Target = target
	for i := len(path) - 1; i >= 0; i-- {
		if path[i].isTarget {
			ev.Phase = PhaseAtTarget
		} else {
			ev.Phase = PhaseCapturing
		}
		invokeTarget(path[i].t, ev, true, invoke)
	}
	for i := 0; i < len(path); i++ {
		if path[i].isTarget {
			ev.Phase = PhaseAtTarget
		} else {
			if !ev.Bubbles {
				continue
			}
			ev.Phase = PhaseBubbling
		}
		invokeTarget(path[i].t, ev, false, invoke)
	}

	ev.Phase = PhaseNone
	ev.CurrentTarget = nil
	ev.path = nil
	ev.dispatching = false
	ev.stopPropagation = false
	ev.stopImmediate = false

	if activationTarget != nil {
		if !ev.canceled {
			activationTarget.activationBehavior(ev, invoke)
		} else if preState != nil {
			activationTarget.legacyCanceledActivation(preState)
		}
	}
	return !ev.canceled
}

func invokeTarget(t EventTarget, ev *Event, capturing bool, invoke InvokeFunc) {
	if ev.stopPropagation {
		return
	}
	ev.CurrentTarget = t
	if n, ok := t.(*Node); ok && n.rare == nil {
		return
	}
	ll := t.Listeners()
	if ll == nil || len(ll.list) == 0 {
		return
	}
	listeners := ll.All()
	for _, l := range listeners {
		if l.Removed || l.Type != ev.Type {
			continue
		}
		if capturing && !l.Capture || !capturing && l.Capture {
			continue
		}
		if l.Once {
			ll.RemoveListener(l)
		}
		if l.Passive {
			ev.inPassive = true
		}
		if invoke != nil {
			invoke(l, ev)
		}
		ev.inPassive = false
		if ev.stopImmediate {
			break
		}
	}
}

// ---------------------------------------------------------------------------
// Activation behavior

type activationState struct {
	checked       bool
	indeterminate bool
	radioPrev     *Node
}

func (n *Node) hasActivationBehavior() bool {
	if !n.IsHTML() {
		return n.IsLink()
	}
	switch n.LocalName {
	case "a", "area":
		return n.HasAttribute("href")
	case "input":
		switch n.InputType() {
		case "checkbox", "radio", "submit", "image", "reset", "button", "file", "color":
			return true
		}
	case "button", "label":
		return true
	case "summary":
		p := n.Parent
		return p.IsHTMLElement("details") && p.firstSummary() == n
	}
	return false
}

func (n *Node) legacyPreActivation() *activationState {
	if !n.IsHTMLElement("input") {
		return nil
	}
	switch n.InputType() {
	case "checkbox":
		st := &activationState{checked: n.Checked(), indeterminate: n.Indeterminate()}
		n.SetChecked(!st.checked)
		n.SetIndeterminate(false)
		return st
	case "radio":
		st := &activationState{checked: n.Checked()}
		for _, r := range n.RadioGroup() {
			if r != n && r.Checked() {
				st.radioPrev = r
			}
		}
		n.SetChecked(true)
		return st
	}
	return nil
}

func (n *Node) legacyCanceledActivation(st *activationState) {
	if !n.IsHTMLElement("input") {
		return
	}
	switch n.InputType() {
	case "checkbox":
		n.SetChecked(st.checked)
		n.SetIndeterminate(st.indeterminate)
	case "radio":
		if st.radioPrev != nil && st.radioPrev.Parent != nil {
			st.radioPrev.SetChecked(true)
		} else {
			n.SetChecked(st.checked)
		}
	}
}

func (n *Node) activationBehavior(ev *Event, invoke InvokeFunc) {
	if n.IsHTMLElement("input") {
		switch n.InputType() {
		case "checkbox", "radio":
			if n.IsConnected() {
				in := NewEvent("input", true, false)
				in.Composed = true
				in.IsTrusted = true
				DispatchTo(n, in, invoke)
				ch := NewEvent("change", true, false)
				ch.IsTrusted = true
				DispatchTo(n, ch, invoke)
			}
			return
		}
	}
	if n.IsHTMLElement("summary") {
		p := n.Parent
		if p.HasAttribute("open") {
			p.RemoveAttribute("open")
		} else {
			p.SetAttribute("open", "")
		}
		return
	}
	if d := n.OwnerDocument; d != nil && d.ActivationHook != nil {
		d.ActivationHook(n, ev)
	}
}
