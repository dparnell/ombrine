package webapi

import (
	"browser/js"
)

type perfEntry struct {
	name, typ       string
	start, duration float64
	detail          js.Value
}

type perfState struct {
	entries []*perfEntry
}

const maxPerfEntries = 10000

func (w *Window) perfEntryObject(e *perfEntry) js.Value {
	cl := w.classes["PerformanceEntry"]
	switch e.typ {
	case "mark":
		cl = w.classes["PerformanceMark"]
	case "measure":
		cl = w.classes["PerformanceMeasure"]
	}
	return w.rt.NewHostObject(cl.JS, e).Value()
}

func (w *Window) installPerformance(win *Class) {
	pe := w.DefineClass("PerformanceEntry", "", nil, 0)
	eh := func(c *Call) *perfEntry { return HostAs[*perfEntry](c) }
	pe.Getter("name", func(c *Call) js.Value { return Str(eh(c).name) })
	pe.Getter("entryType", func(c *Call) js.Value { return Str(eh(c).typ) })
	pe.Getter("startTime", func(c *Call) js.Value { return Num(eh(c).start) })
	pe.Getter("duration", func(c *Call) js.Value { return Num(eh(c).duration) })
	pe.Method("toJSON", 0, func(c *Call) js.Value {
		e := eh(c)
		return w.PlainObject("name", e.name, "entryType", e.typ, "startTime", e.start, "duration", e.duration).Value()
	})
	pm := w.DefineClass("PerformanceMark", "PerformanceEntry", func(c *Call) js.Value {
		c.Need(1)
		e := w.makeMark(c)
		c.This.Object().SetHost(e)
		return js.Undefined
	}, 1)
	pm.Getter("detail", func(c *Call) js.Value { return eh(c).detail })
	pms := w.DefineClass("PerformanceMeasure", "PerformanceEntry", nil, 0)
	pms.Getter("detail", func(c *Call) js.Value { return eh(c).detail })

	p := w.DefineClass("Performance", "EventTarget", nil, 0)
	ps := &w.perf
	p.Method("now", 0, func(c *Call) js.Value { return Num(w.nowMS()) })
	p.Getter("timeOrigin", func(c *Call) js.Value {
		return Num(float64(w.timeOrigin.UnixNano()) / 1e6)
	})
	p.Method("mark", 1, func(c *Call) js.Value {
		c.Need(1)
		e := w.makeMark(c)
		if len(ps.entries) < maxPerfEntries {
			ps.entries = append(ps.entries, e)
		}
		return w.perfEntryObject(e)
	})
	findMark := func(c *Call, name string) float64 {
		for i := len(ps.entries) - 1; i >= 0; i-- {
			if ps.entries[i].typ == "mark" && ps.entries[i].name == name {
				return ps.entries[i].start
			}
		}
		if name == "navigationStart" || name == "fetchStart" {
			return 0
		}
		c.DOMError("SyntaxError", "The mark '"+name+"' does not exist.")
		return 0
	}
	p.Method("measure", 1, func(c *Call) js.Value {
		c.Need(1)
		name := c.Str(0)
		start, end := 0.0, w.nowMS()
		detail := js.Null
		if o := c.Obj(1); o != nil {
			if v := c.Get(o, "start"); !v.IsUndefined() {
				if v.IsString() {
					start = findMark(c, v.StringValue())
				} else {
					start = w.toNum(v)
				}
			}
			if v := c.Get(o, "end"); !v.IsUndefined() {
				if v.IsString() {
					end = findMark(c, v.StringValue())
				} else {
					end = w.toNum(v)
				}
			}
			if v := c.Get(o, "duration"); !v.IsUndefined() {
				end = start + w.toNum(v)
			}
			detail = c.Get(o, "detail")
		} else {
			if c.Has(1) {
				start = findMark(c, c.Str(1))
			}
			if c.Has(2) {
				end = findMark(c, c.Str(2))
			}
		}
		e := &perfEntry{name: name, typ: "measure", start: start, duration: end - start, detail: detail}
		if len(ps.entries) < maxPerfEntries {
			ps.entries = append(ps.entries, e)
		}
		return w.perfEntryObject(e)
	})
	list := func(f func(e *perfEntry) bool) js.Value {
		var vals []js.Value
		for _, e := range ps.entries {
			if f(e) {
				vals = append(vals, w.perfEntryObject(e))
			}
		}
		return w.NewArray(vals...)
	}
	p.Method("getEntries", 0, func(c *Call) js.Value { return list(func(*perfEntry) bool { return true }) })
	p.Method("getEntriesByType", 1, func(c *Call) js.Value {
		t := c.Str(0)
		return list(func(e *perfEntry) bool { return e.typ == t })
	})
	p.Method("getEntriesByName", 1, func(c *Call) js.Value {
		n := c.Str(0)
		t, hasT := c.NullableStr(1)
		return list(func(e *perfEntry) bool { return e.name == n && (!hasT || e.typ == t) })
	})
	clear := func(typ string) Fn {
		return func(c *Call) js.Value {
			name, has := c.NullableStr(0)
			out := ps.entries[:0]
			for _, e := range ps.entries {
				if e.typ == typ && (!has || e.name == name) {
					continue
				}
				out = append(out, e)
			}
			ps.entries = out
			return js.Undefined
		}
	}
	p.Method("clearMarks", 0, clear("mark"))
	p.Method("clearMeasures", 0, clear("measure"))
	p.Method("clearResourceTimings", 0, func(c *Call) js.Value { return js.Undefined })
	p.Method("setResourceTimingBufferSize", 1, func(c *Call) js.Value { return js.Undefined })
	p.Method("toJSON", 0, func(c *Call) js.Value {
		return w.PlainObject("timeOrigin", float64(w.timeOrigin.UnixNano())/1e6).Value()
	})
	origin := float64(w.timeOrigin.UnixNano()) / 1e6
	timing := w.rt.NewObject()
	for _, k := range []string{"navigationStart", "fetchStart", "domainLookupStart", "domainLookupEnd", "connectStart",
		"connectEnd", "requestStart", "responseStart", "responseEnd", "domLoading", "domInteractive",
		"domContentLoadedEventStart", "domContentLoadedEventEnd", "domComplete", "loadEventStart", "loadEventEnd"} {
		timing.DefineDataProperty(k, Num(origin), false, true, true)
	}
	for _, k := range []string{"unloadEventStart", "unloadEventEnd", "redirectStart", "redirectEnd", "secureConnectionStart"} {
		timing.DefineDataProperty(k, Num(0), false, true, true)
	}
	p.Getter("timing", func(c *Call) js.Value { return timing.Value() })
	nav := w.PlainObject("type", 0, "redirectCount", 0)
	p.Getter("navigation", func(c *Call) js.Value { return nav.Value() })
	t := &Target{}
	w.performanceObj = w.rt.NewHostObject(p.JS, t)
	t.obj = w.performanceObj
	win.Getter("performance", func(c *Call) js.Value { return w.performanceObj.Value() })

	// PerformanceObserver (no entries are ever delivered except marks/measures
	// already buffered when buffered:true).
	po := w.DefineClass("PerformanceObserver", "", func(c *Call) js.Value {
		c.Need(1)
		c.This.Object().SetHost(&struct{ cb js.Value }{c.Arg(0)})
		return js.Undefined
	}, 1)
	po.Method("observe", 0, func(c *Call) js.Value { return js.Undefined })
	po.Method("disconnect", 0, func(c *Call) js.Value { return js.Undefined })
	po.Method("takeRecords", 0, func(c *Call) js.Value { return w.NewArray() })
	po.Ctor().DefineDataProperty("supportedEntryTypes", w.StrArray([]string{"mark", "measure"}), false, true, true)
}

func (w *Window) makeMark(c *Call) *perfEntry {
	e := &perfEntry{name: c.Str(0), typ: "mark", start: w.nowMS(), detail: js.Null}
	if o := c.Obj(1); o != nil {
		if v := c.Get(o, "startTime"); !v.IsUndefined() {
			e.start = w.toNum(v)
			if e.start < 0 {
				c.TypeError("startTime cannot be negative")
			}
		}
		if v := c.Get(o, "detail"); !v.IsUndefined() {
			s, err := w.serialize(v)
			c.Check(err)
			e.detail = w.deserialize(s)
		}
	}
	return e
}
