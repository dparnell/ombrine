package js

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// runHostile runs src in a fresh runtime with the given setup and returns
// the error, failing the test if it takes longer than limit.
func runHostile(t *testing.T, src string, limit time.Duration, setup func(rt *Runtime)) (*Runtime, error) {
	t.Helper()
	rt := New()
	if setup != nil {
		setup(rt)
	}
	done := make(chan error, 1)
	go func() {
		_, err := rt.RunScript("hostile.js", src)
		if err == nil {
			err = rt.RunJobsErr()
		}
		done <- err
	}()
	select {
	case err := <-done:
		return rt, err
	case <-time.After(limit):
		rt.Interrupt("test watchdog")
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		t.Fatalf("script did not finish within %v", limit)
		return rt, nil
	}
}

func isInterrupted(err error) bool {
	var ie *InterruptedError
	return errors.As(err, &ie)
}

func TestInterruptInfiniteLoop(t *testing.T) {
	cases := []string{
		`for (;;) {}`,
		`while (true) { try { } finally { } }`,
		`for (;;) { try { for(;;){} } catch (e) {} finally { continue; } }`,
		`function f() { for(;;){} } f()`,
		`function* g() { for(;;) yield 1 } for (const x of g()) {}`,
		`(async () => { for (;;) await null })()`,
		`function p() { Promise.resolve().then(p) } p()`,
		`new Array(1e7).fill(0).sort((a,b) => { for(;;){} })`,
		`var a = []; a.length = 2**32-1; a.indexOf(1)`,
		`"x".repeat(2**27).replace(/x/g, () => "y")`,
		`[].join.call({length: 2**32-1})`,
		`var s = JSON.stringify(new Array(2**24).fill(new Array(100).fill(1)))`,
		`/(a+)+$/.test("a".repeat(5000) + "b")`,
		`label: for(;;) { continue label }`,
		`do {} while (1)`,
		`for (var k in new Proxy({}, {ownKeys() { for(;;){} }})) {}`,
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			_, err := runHostile(t, src, 10*time.Second, func(rt *Runtime) {
				go func() {
					time.Sleep(100 * time.Millisecond)
					rt.Interrupt("stop")
				}()
			})
			if err == nil {
				t.Fatalf("expected interruption")
			}
			if !isInterrupted(err) && !strings.Contains(err.Error(), "RangeError") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestInterruptNotCatchable(t *testing.T) {
	rt, err := runHostile(t, `
		var caught = false, fin = false;
		try { for(;;){} } catch (e) { caught = true } finally { fin = true }
	`, 10*time.Second, func(rt *Runtime) {
		go func() {
			time.Sleep(50 * time.Millisecond)
			rt.Interrupt("stop")
		}()
	})
	if !isInterrupted(err) {
		t.Fatalf("want InterruptedError, got %v", err)
	}
	// runtime remains usable afterwards and the interrupt is cleared
	v, err := rt.RunScript("after.js", "caught + ':' + fin + ':' + (1+1)")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.StringValue(); got != "false:false:2" {
		t.Fatalf("got %q", got)
	}
}

func TestTimeLimit(t *testing.T) {
	start := time.Now()
	_, err := runHostile(t, `var fin = 0; try { while(true){} } finally { fin = 1; while(true){} }`, 10*time.Second, func(rt *Runtime) {
		rt.SetTimeLimit(200 * time.Millisecond)
	})
	if !isInterrupted(err) {
		t.Fatalf("want InterruptedError, got %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("time limit not honored promptly: %v", d)
	}
}

func TestInfiniteRecursion(t *testing.T) {
	cases := []string{
		`function f() { return f() } f()`,
		`function f() { return [1].map(f) } f()`,
		`var o = { get x() { return this.x } }; o.x`,
		`var o = { toString() { return String(this) } }; String(o)`,
		`var o = { valueOf() { return +this } }; +o`,
		`class A { constructor() { new A() } } new A()`,
		`function f() { try { f() } finally { f() } } f()`,
		`var p = new Proxy({}, { get(t, k, r) { return r[k] } }); p.x`,
		`function f() { JSON.parse("1", f) ; return JSON.stringify({toJSON: f}) } f()`,
		`function f() { return Reflect.apply(f, null, []) } f()`,
		`function f() { return f.call() } f()`,
		`function f() { return f.apply() } f()`,
		`function f() { return [].sort.call([2,1], f) } f()`,
		`function f() { "a".replace(/a/, f) } f()`,
		`function* g() { yield* g() } [...g()]`,
		`function f() { eval("f()") } f()`,
		`function f() { new Function("f()")() } f()`,
		`function f() { return Array.from({length: 1}, f) } f()`,
		`var o = {}; o.__defineGetter__("x", function () { return o.x }); o.x`,
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			_, err := runHostile(t, src, 20*time.Second, func(rt *Runtime) { rt.SetTimeLimit(3 * time.Second) })
			if err == nil {
				t.Fatalf("expected RangeError")
			}
			if !strings.Contains(err.Error(), "RangeError") && !isInterrupted(err) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRecursionCatchable(t *testing.T) {
	rt := New()
	v, err := rt.RunScript("r.js", `
		function f(n) { return f(n + 1) }
		var r; try { f(0) } catch (e) { r = e instanceof RangeError } r`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.BoolValue() {
		t.Fatal("RangeError not catchable")
	}
	rt.SetMaxCallDepth(100)
	v, err = rt.RunScript("r2.js", `var d = 0; function g() { d++; g() } try { g() } catch (e) {} d`)
	if err != nil {
		t.Fatal(err)
	}
	if n := v.Float(); n > 101 || n < 90 {
		t.Fatalf("depth %v", n)
	}
}

func TestMemoryBlowup(t *testing.T) {
	cases := []string{
		`var s = "x"; for (;;) s += s`,
		`var s = "xy"; while (true) s = s + s + s`,
		`new Array(1e9).fill(0)`,
		`var a = []; for (;;) a.push(new Array(1e5).fill(1))`,
		`"x".repeat(2**30)`,
		`"x".padStart(2**30)`,
		`var a = [1]; for (;;) a = a.concat(a)`,
		`new ArrayBuffer(2**40)`,
		`var a = []; a[2**32-2] = 1; a.join("abcdefgh")`,
		`var s = "x".repeat(2**20); var arr = []; for (;;) arr.push(s + arr.length)`,
		`var o = {}; for (var i = 0;; i++) o["k" + i] = i`,
		`Array.from({length: 2**31})`,
		`var a = new Array(2**20).fill("abcdefghij"); for(;;) a = [a.join(""), a.join("")]`,
		`JSON.parse("[" + "1,".repeat(1e8) + "1]")`,
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			_, err := runHostile(t, src, 60*time.Second, func(rt *Runtime) {
				rt.SetMemoryLimit(256 << 20)
				rt.SetTimeLimit(30 * time.Second)
			})
			if err == nil {
				t.Fatalf("expected failure")
			}
			msg := err.Error()
			if !isInterrupted(err) && !strings.Contains(msg, "RangeError") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestDeepNesting(t *testing.T) {
	cases := map[string]string{
		"brackets":      strings.Repeat("[", 100000),
		"brackets-ok":   strings.Repeat("[", 100000) + strings.Repeat("]", 100000),
		"parens":        strings.Repeat("(", 100000) + "1" + strings.Repeat(")", 100000),
		"braces":        strings.Repeat("{", 100000) + strings.Repeat("}", 100000),
		"objects":       "x=" + strings.Repeat("{a:", 100000) + "1" + strings.Repeat("}", 100000),
		"unary":         strings.Repeat("-", 100000) + "1",
		"not":           strings.Repeat("!", 100000) + "1",
		"ternary":       strings.Repeat("a?b:", 100000) + "c",
		"arrows":        strings.Repeat("()=>", 100000) + "1",
		"functions":     strings.Repeat("function f(){", 100000) + strings.Repeat("}", 100000),
		"if":            strings.Repeat("if(1)", 100000) + ";",
		"binary":        "1" + strings.Repeat("+1", 200000),
		"assign":        strings.Repeat("a=", 100000) + "1",
		"templates":     strings.Repeat("`${", 50000) + strings.Repeat("}`", 50000),
		"new":           strings.Repeat("new ", 100000) + "X",
		"members":       "a" + strings.Repeat(".b", 200000),
		"calls":         "f" + strings.Repeat("()", 200000),
		"json-deep":     `JSON.parse("` + strings.Repeat("[", 100000) + strings.Repeat("]", 100000) + `")`,
		"regexp-groups": "/" + strings.Repeat("(", 50000) + strings.Repeat(")", 50000) + "/",
		"destructuring": "var " + strings.Repeat("[", 100000) + "a" + strings.Repeat("]", 100000) + "=[]",
		"blocks-labels": strings.Repeat("l:", 100000) + ";",
		"comma":         strings.Repeat("1,", 200000) + "1",
		"array-elems":   "[" + strings.Repeat("1,", 200000) + "]",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := runHostile(t, src, 30*time.Second, func(rt *Runtime) { rt.SetTimeLimit(20 * time.Second) })
			_ = err // any error is acceptable; it must simply not crash or hang
		})
	}
}

func TestDeepRuntimeStructures(t *testing.T) {
	cases := []string{
		`var a = []; for (var i = 0; i < 1e6; i++) a = [a]; JSON.stringify(a)`,
		`var a = []; for (var i = 0; i < 1e6; i++) a = [a]; String(a)`,
		`var o = {}; for (var i = 0; i < 1e6; i++) o = {o}; JSON.stringify(o)`,
		`var a = []; for (var i = 0; i < 1e6; i++) a = [a]; a.flat(Infinity)`,
		`var p = {}; for (var i = 0; i < 1e6; i++) p = new Proxy(p, {}); p.x`,
		`var p = {}; for (var i = 0; i < 1e6; i++) p = new Proxy(p, {}); Object.keys(p)`,
		`var f = function () {}; for (var i = 0; i < 1e6; i++) f = f.bind(null); f()`,
		`var o = {}; for (var i = 0; i < 1e6; i++) o = Object.create(o); o.x`,
		`var o = {}; for (var i = 0; i < 1e6; i++) o = Object.create(o); o instanceof Object`,
		`var o = {}; for (var i = 0; i < 1e6; i++) o = Object.create(o); "x" in o`,
		`var p = new Proxy(function(){}, {}); for (var i = 0; i < 1e5; i++) p = new Proxy(p, {}); p()`,
		`var e = new Error(); for (var i = 0; i < 1e5; i++) e = new Error("x", {cause: e}); String(e)`,
		`var a = []; for (var i = 0; i < 1e5; i++) a = [a]; structuredLike = JSON.parse(JSON.stringify(a))`,
		`var m = new Map(); var c = m; for (var i = 0; i < 1e5; i++) { var n = new Map(); c.set(1, n); c = n } String(m)`,
		`var s = ""; for (var i = 0; i < 1e5; i++) s = "(" + s + ")"; s.length`,
		`var s = "a"; for (var i = 0; i < 2e5; i++) s += "b"; s.charCodeAt(100000) + s.indexOf("c")`,
		`var o = {}; for (var i = 0; i < 1e5; i++) o = {__proto__: null, p: o}; JSON.stringify(o)`,
		`var r = "a"; for (var i = 0; i < 1e4; i++) r = "(?:" + r + ")"; new RegExp(r).test("a")`,
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			_, err := runHostile(t, src, 60*time.Second, func(rt *Runtime) {
				rt.SetTimeLimit(30 * time.Second)
				rt.SetMemoryLimit(1 << 30)
			})
			_ = err
		})
	}
}

func TestRegexpCatastrophic(t *testing.T) {
	cases := []string{
		`/(a+)+$/.test("a".repeat(40) + "b")`,
		`/(a|a)*b/.test("a".repeat(40))`,
		`/^(\w+\s?)*$/.test("a".repeat(5000) + "!")`,
		`/(x+x+)+y/.exec("x".repeat(100))`,
		`"a".repeat(40).replace(/(a*)*b/g, "")`,
		`"a".repeat(40).split(/(a*)*b/)`,
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			start := time.Now()
			_, err := runHostile(t, src, 30*time.Second, func(rt *Runtime) { rt.SetRegExpStepLimit(1_000_000) })
			if err == nil {
				// a fast engine may finish; that is fine too
				return
			}
			if !strings.Contains(err.Error(), "RangeError") && !isInterrupted(err) {
				t.Fatalf("unexpected error: %v", err)
			}
			if time.Since(start) > 10*time.Second {
				t.Fatalf("took too long")
			}
		})
	}
	// interrupt honored inside the regexp engine with the default step limit
	_, err := runHostile(t, `/(a+)+$/.test("a".repeat(100) + "b")`, 10*time.Second, func(rt *Runtime) {
		rt.SetRegExpStepLimit(1 << 62)
		go func() {
			time.Sleep(100 * time.Millisecond)
			rt.Interrupt("stop")
		}()
	})
	if !isInterrupted(err) {
		t.Fatalf("want interrupt, got %v", err)
	}
}

func TestHostPanicRecovered(t *testing.T) {
	rt := New()
	boom := rt.NewFunction("boom", 0, func(rt *Runtime, this Value, args []Value) (Value, error) {
		panic("host bug")
	})
	rt.Global().Set(rt, "boom", boom.Value())
	v, err := rt.RunScript("p.js", `var r; try { boom() } catch (e) { r = String(e) } r`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v.StringValue(), "host bug") {
		t.Fatalf("got %q", v.StringValue())
	}
	// runtime state is intact
	v, err = rt.RunScript("q.js", `[1,2,3].map(x => x * 2).join()`)
	if err != nil || v.StringValue() != "2,4,6" {
		t.Fatalf("got %v %v", v, err)
	}
	// panics from nested host -> JS -> host calls
	_, err = rt.RunScript("n.js", `[1].forEach(() => boom())`)
	if err == nil || !strings.Contains(err.Error(), "host bug") {
		t.Fatalf("got %v", err)
	}
	_, err = rt.Call(boom.Value(), Undefined)
	if err == nil {
		t.Fatal("expected error from Call")
	}
}

func TestRuntimeReusableAfterErrors(t *testing.T) {
	rt := New()
	rt.SetMaxCallDepth(500)
	for i := 0; i < 5; i++ {
		_, _ = rt.RunScript("a.js", `function f(){f()} f()`)
		_, _ = rt.RunScript("b.js", `throw new Error("x")`)
		_, _ = rt.RunScript("c.js", `(`)
		_, _ = rt.RunScript("d.js", `function* g(){ try { yield 1 } finally { throw 2 } } var it = g(); it.next(); it.return()`)
	}
	v, err := rt.RunScript("e.js", `var s = 0; for (var i = 0; i < 100; i++) s += i; s`)
	if err != nil || v.Float() != 4950 {
		t.Fatalf("got %v %v", v, err)
	}
}

func TestFuzzishInputsNoPanic(t *testing.T) {
	srcs := []string{
		"`${", "/[/", "a?.b`c`", "class { #x; m() { delete this.#x } }", "async function f(){ for await (x of y) }",
		"({a:1} = 1)", "for (let let of x);", "new.target", "super()", "yield = 1", "function*g(){ yield\n* 2 }",
		"let [a, ...b,] = c", "0b2", "08.5", "1_", "'\\u{110000}'", "\"\\\n\"", "<!-- html comment\n1", "-->x",
		"a\u2028b", "/(?<a>.)\\k<b>/", "x = {get a(){}, get a(){}}", "'use strict'; with (a) {}", "label: label: 1",
		"({...a, ...b} = c)", "import('x')", "import.meta", "export default 1", "#x in y", "class A { static { await } }",
		"for (async of x);", "async () => await", "(a, b) => { 'use strict'; }", "function f(a = super.x) {}",
	}
	rt := New()
	for _, s := range srcs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panic on %q: %v", s, r)
				}
			}()
			_, _ = rt.RunScript("f.js", s)
		}()
	}
}
