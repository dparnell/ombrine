package engine

import (
	"strings"
	"time"

	"browser/anim"
	"browser/dom"
	"browser/webapi"
)

// CSS animations and transitions: each document owns an anim.Timeline that
// overrides computed styles through style.Resolver.Override. Updated once
// per rendering step, after requestAnimationFrame callbacks and before
// layout (see anim/README.md).

// updateAnimations advances the document's timeline. It returns true when
// animated values changed (the caller must relayout and repaint).
func (ds *docState) updateAnimations() bool {
	if ds.unloaded || ds.res == nil {
		return false
	}
	if ds.anim == nil {
		tl := anim.New()
		tl.OnEvent = ds.queueAnimationEvent
		ds.anim = tl
		ds.res.Override = tl.Apply
	}
	if !ds.anim.Update(ds.doc, ds.res, time.Since(ds.start)) {
		return false
	}
	ds.res.InvalidateStyles()
	ds.resGen++ // forces relayout and a full repaint
	return true
}

// animationsRunning reports whether the timeline needs further frames.
func (ds *docState) animationsRunning() bool {
	return ds.anim != nil && !ds.unloaded && ds.anim.Running()
}

func (ds *docState) queueAnimationEvent(e anim.Event) {
	if e.Target == nil {
		return
	}
	iface := "AnimationEvent"
	data := &webapi.EventData{AnimationName: e.Name, ElapsedTime: e.ElapsedTime, PseudoElement: e.PseudoElement}
	if strings.HasPrefix(e.Type, "transition") {
		iface = "TransitionEvent"
		data = &webapi.EventData{PropertyName: e.Name, ElapsedTime: e.ElapsedTime, PseudoElement: e.PseudoElement}
	}
	cancelable := false
	ev := dom.NewEvent(e.Type, true, cancelable)
	ev.IsTrusted = true
	ev.Interface = iface
	ev.Detail = data
	target := e.Target
	ds.post("dom-manipulation", func() { ds.win.DispatchEvent(target, ev) })
}
