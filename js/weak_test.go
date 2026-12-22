package js

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func gcAndRun(t *testing.T, rt *Runtime, src string) Value {
	t.Helper()
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
	time.Sleep(10 * time.Millisecond) // let cleanups run
	rt.RunJobs()
	v, err := rt.RunScript("t.js", src)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestWeakRefCollected(t *testing.T) {
	rt := New()
	if _, err := rt.RunScript("a.js", `var keep = {}; var w1 = new WeakRef(keep); var w2; (function () { w2 = new WeakRef({big: new Array(1000)}) })();
		var same = w2.deref() !== undefined;`); err != nil {
		t.Fatal(err)
	}
	if v := gcAndRun(t, rt, `same && w1.deref() === keep && w2.deref() === undefined`); !v.BoolValue() {
		v2, _ := rt.RunScript("x.js", `[same, w1.deref() === keep, w2.deref()]`)
		t.Fatalf("WeakRef semantics wrong: %v", v2.Export())
	}
	// symbols
	if _, err := rt.RunScript("s.js", `var ws = new WeakRef(Symbol.iterator); var wu; (function () { wu = new WeakRef(Symbol("x")) })()`); err != nil {
		t.Fatal(err)
	}
	if v := gcAndRun(t, rt, `ws.deref() === Symbol.iterator && wu.deref() === undefined`); !v.BoolValue() {
		t.Fatal("symbol WeakRef")
	}
}

func TestFinalizationRegistry(t *testing.T) {
	rt := New()
	var notified atomic.Int32
	rt.SetWeakNotify(func() { notified.Add(1) })
	if _, err := rt.RunScript("a.js", `var log = [];
		var reg = new FinalizationRegistry(h => log.push(h));
		(function () {
			for (var i = 0; i < 10; i++) reg.register({i}, "held" + i);
			var tok = {};
			reg.register({}, "unregistered", tok);
			reg.unregister(tok);
			var obj = {}; reg.register(obj, "self-token", obj);
		})();
		var live = {}; reg.register(live, "live");`); err != nil {
		t.Fatal(err)
	}
	v := gcAndRun(t, rt, `log.sort().join()`)
	want := "held0,held1,held2,held3,held4,held5,held6,held7,held8,held9,self-token"
	if v.StringValue() != want {
		t.Fatalf("callbacks: %q", v.StringValue())
	}
	if notified.Load() == 0 {
		t.Fatal("notify not called")
	}
}

func TestWeakMapEphemeron(t *testing.T) {
	rt := New()
	if _, err := rt.RunScript("a.js", `var wm = new WeakMap, ws = new WeakSet, wr, wv, k2 = {};
		(function () {
			var k = {};
			var v = {back: k, payload: new Array(100)};  // value references its key
			wm.set(k, v);
			ws.add(k);
			wr = new WeakRef(k);
			wv = new WeakRef(v);
		})();
		wm.set(k2, 1); ws.add(k2);
		var sk = Symbol("s"); wm.set(sk, 5);`); err != nil {
		t.Fatal(err)
	}
	v := gcAndRun(t, rt, `[wr.deref(), wv.deref(), wm.get(k2), ws.has(k2), wm.get(sk), wm.has({}), wm.delete(k2), wm.has(k2), ws.has(k2)].map(String).join()`)
	if v.StringValue() != "undefined,undefined,1,true,5,false,true,false,true" {
		t.Fatalf("got %q", v.StringValue())
	}
	// a collected WeakMap does not keep values alive on long-lived keys
	if _, err := rt.RunScript("b.js", `var key = {}, wv2;
		(function () { var m = new WeakMap; var val = {}; m.set(key, val); wv2 = new WeakRef(val) })();`); err != nil {
		t.Fatal(err)
	}
	gcAndRun(t, rt, `1`)
	if v := gcAndRun(t, rt, `wv2.deref() === undefined`); !v.BoolValue() {
		t.Fatal("dead WeakMap keeps values alive on its keys")
	}
}

// A WeakRef target stays alive during the job that created or dereferenced it.
func TestWeakRefKeptDuringJob(t *testing.T) {
	rt := New()
	v, err := rt.RunScript("a.js", `var w = new WeakRef({}); var r = []; for (var i = 0; i < 1e5; i++) { var x = [i]; } r.push(w.deref() !== undefined); r.join()`)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	if v.StringValue() != "true" {
		t.Fatal("target collected within its job")
	}
}
