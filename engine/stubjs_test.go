package engine

import (
	"image"
	"sort"
	"strings"
	"time"

	"browser/dom"
	"browser/js"
)

// stubWindow is a tiny script window for engine tests that do not depend
// on package webapi: console.log, timers, rAF, queueMicrotask,
// document.write, and a log of dispatched events.
type stubWindow struct {
	h      *host
	rt     *js.Runtime
	timers []*stubTimer
	seq    int
	rafs   []js.Value
}

type stubTimer struct {
	id       int
	due      time.Time
	fn       js.Value
	interval time.Duration
	seq      int
}

func newStubWindow(h *host) scriptWindow {
	w := &stubWindow{h: h, rt: js.New()}
	w.rt.SetTimeLimit(h.ds.p.cfg.ScriptTimeLimit)
	g := w.rt.Global()
	con := w.rt.NewObject()
	logf := func(level string) *js.Object {
		return w.rt.NewFunction(level, 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
			var parts []string
			for _, a := range args {
				s, _ := rt.ToString(a)
				parts = append(parts, s)
			}
			h.Console(level, strings.Join(parts, " "))
			return js.Undefined, nil
		})
	}
	con.Set(w.rt, "log", logf("log").Value())
	con.Set(w.rt, "error", logf("error").Value())
	g.Set(w.rt, "console", con.Value())
	addTimer := func(repeat bool) *js.Object {
		return w.rt.NewFunction("setTimeout", 2, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
			if len(args) == 0 {
				return js.Undefined, nil
			}
			ms := 0.0
			if len(args) > 1 {
				ms, _ = rt.ToNumber(args[1])
			}
			w.seq++
			t := &stubTimer{id: w.seq, seq: w.seq, fn: args[0], due: time.Now().Add(time.Duration(ms * float64(time.Millisecond)))}
			if repeat {
				t.interval = time.Duration(ms*float64(time.Millisecond)) + time.Millisecond
			}
			w.timers = append(w.timers, t)
			return js.Number(float64(t.id)), nil
		})
	}
	g.Set(w.rt, "setTimeout", addTimer(false).Value())
	g.Set(w.rt, "setInterval", addTimer(true).Value())
	clear := w.rt.NewFunction("clearTimeout", 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		if len(args) > 0 {
			id, _ := rt.ToNumber(args[0])
			for i, t := range w.timers {
				if float64(t.id) == id {
					w.timers = append(w.timers[:i], w.timers[i+1:]...)
					break
				}
			}
		}
		return js.Undefined, nil
	})
	g.Set(w.rt, "clearTimeout", clear.Value())
	g.Set(w.rt, "clearInterval", clear.Value())
	g.Set(w.rt, "requestAnimationFrame", w.rt.NewFunction("requestAnimationFrame", 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		if len(args) > 0 {
			w.rafs = append(w.rafs, args[0])
		}
		return js.Number(float64(len(w.rafs))), nil
	}).Value())
	g.Set(w.rt, "queueMicrotask", w.rt.NewFunction("queueMicrotask", 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		if len(args) > 0 {
			fn := args[0]
			rt.EnqueueJob(func() { rt.Call(fn, js.Undefined) })
		}
		return js.Undefined, nil
	}).Value())
	doc := w.rt.NewObject()
	doc.Set(w.rt, "write", w.rt.NewFunction("write", 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		var b strings.Builder
		for _, a := range args {
			s, _ := rt.ToString(a)
			b.WriteString(s)
		}
		h.DocumentWrite(b.String())
		return js.Undefined, nil
	}).Value())
	g.Set(w.rt, "document", doc.Value())
	return w
}

func (w *stubWindow) report(err error) {
	if err != nil {
		w.h.Console("error", err.Error())
	}
}

func (w *stubWindow) ExecuteScript(el *dom.Node, src, url string) {
	w.rt.ClearInterrupt()
	_, err := w.rt.RunScript(url, src)
	w.report(err)
}

func (w *stubWindow) ExecuteModule(el *dom.Node, src, url string) { w.ExecuteScript(el, src, url) }

func (w *stubWindow) DispatchEvent(target *dom.Node, ev *dom.Event) bool {
	name := "window"
	if target != nil {
		name = target.LocalName
		if target.Type == dom.DocumentNode {
			name = "document"
		}
		if id := target.ID(); id != "" {
			name += "#" + id
		}
	}
	switch ev.Type {
	case "load", "error", "click", "input", "change", "submit", "keydown", "focus", "blur", "DOMContentLoaded", "popstate", "hashchange", "beforeinput", "wheel", "scroll":
		w.h.Console("event", ev.Type+":"+name)
	}
	if target == nil {
		return true
	}
	return dom.Dispatch(target, ev, func(l *dom.Listener, e *dom.Event) {
		if f, ok := l.Callback.(func(*dom.Event)); ok {
			f(e)
		}
	})
}

func (w *stubWindow) NextTimerDeadline() (time.Time, bool) {
	if len(w.timers) == 0 {
		return time.Time{}, false
	}
	best := w.timers[0].due
	for _, t := range w.timers {
		if t.due.Before(best) {
			best = t.due
		}
	}
	return best, true
}

func (w *stubWindow) RunDueTimers(now time.Time) {
	var due []*stubTimer
	keep := w.timers[:0]
	for _, t := range w.timers {
		if !t.due.After(now) {
			due = append(due, t)
		} else {
			keep = append(keep, t)
		}
	}
	w.timers = keep
	sort.Slice(due, func(i, j int) bool {
		if due[i].due.Equal(due[j].due) {
			return due[i].seq < due[j].seq
		}
		return due[i].due.Before(due[j].due)
	})
	for _, t := range due {
		w.rt.ClearInterrupt()
		_, err := w.rt.Call(t.fn, js.Undefined)
		w.report(err)
		w.rt.RunJobs()
		if t.interval > 0 {
			t.due = now.Add(t.interval)
			w.timers = append(w.timers, t)
		}
	}
}

func (w *stubWindow) HasAnimationFrameCallbacks() bool { return len(w.rafs) > 0 }

func (w *stubWindow) RunAnimationFrameCallbacks(ts float64) {
	cbs := w.rafs
	w.rafs = nil
	for _, fn := range cbs {
		_, err := w.rt.Call(fn, js.Undefined, js.Number(ts))
		w.report(err)
	}
}

func (w *stubWindow) PerformMicrotaskCheckpoint() { w.rt.RunJobs() }
func (w *stubWindow) CanvasBitmap(*dom.Node) *image.RGBA {
	return nil
}
func (w *stubWindow) FireLifecycle(name string) {
	w.h.Console("event", name)
}
func (w *stubWindow) Close()               {}
func (w *stubWindow) Interrupt(reason any) { w.rt.Interrupt(reason) }
