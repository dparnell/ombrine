package js

import (
	"runtime"
	"testing"
)

// TestMemCalibration compares measured sizes with the real Go heap growth.
func TestMemCalibration(t *testing.T) {
	cases := []string{
		`var a = []; function* g() { yield 1; yield 2 } for (var i = 0; i < 100000; i++) { var it = g(); it.next(); a.push(it) }`,
		`var a = []; for (var i = 0; i < 100000; i++) a.push({x: i, y: "s" + i})`,
		`var a = []; for (var i = 0; i < 100000; i++) { let b = i; a.push(() => b) }`,
		`var a = []; for (var i = 0; i < 100000; i++) a.push(new Map([[i, i]]))`,
		`var a = []; for (var i = 0; i < 100000; i++) a.push(new Promise(() => {}))`,
		`var a = []; for (var i = 0; i < 100000; i++) a.push([1, 2, 3])`,
		`var p = new Promise(() => {}); for (var i = 0; i < 100000; i++) p.then(() => {})`,
		`var a = []; function f(n) { return n ? f(n - 1) : new Error("x") } for (var i = 0; i < 10000; i++) a.push(f(50))`,
	}
	for _, src := range cases {
		rt := New()
		rt.SetMemoryLimit(0)
		base := rt.MeasureMemory()
		runtime.GC()
		h0 := liveHeapBytes()
		if _, err := rt.RunScript("c.js", src); err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		h1 := liveHeapBytes()
		m := rt.MeasureMemory() - base
		t.Logf("heap +%7d KB measured +%7d KB  (%.2f)  %s", (h1-h0)>>10, m>>10, float64(m)/float64(h1-h0), src[:40])
		runtime.KeepAlive(rt)
	}
}
