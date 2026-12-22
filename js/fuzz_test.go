package js

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fuzzSeeds are small scripts touching the areas most likely to break
// engine invariants (re-entrancy, exotic objects, limits).
var fuzzSeeds = []string{
	`var a = [1,2,3]; a.splice(0, {valueOf() { a.length = 0; return 2 }}, 4, 5); a.slice(0, {valueOf() { a.length = 1; return 9 }})`,
	`var a = []; a.length = 4294967295; a.forEach(x => x); [...a]`,
	`var b = new ArrayBuffer(16, {maxByteLength: 64}); var t = new Uint8Array(b); t.fill({valueOf() { b.resize(0); return 1 }}); t.set([1], 0)`,
	`var p = new Proxy({}, {ownKeys() { return ["a", "a"] }, get(t, k, r) { return r[k] }}); try { Object.keys(p) } catch (e) {} p.x`,
	`function* g() { try { yield 1 } finally { yield 2 } } var it = g(); it.next(); it.return(3); for (var x of g()) break`,
	`async function f() { await null; throw 1 } f().catch(e => e); Promise.resolve().then(function p() { Promise.resolve().then(p) })`,
	`class A { #x = 1; static m(o) { return #x in o } constructor() { return new Proxy(this, {}) } } class B extends A { constructor() { super(); super.x = 1 } } new B`,
	`1n << 1000000n; 2n ** 64n; BigInt("0x" + "f".repeat(100)); BigInt.asUintN(64, -1n)`,
	`/(a+)+$/.test("aaaaaaaaaaaaaaaaaaaaaaaa!"); "abc".replace(/(?<x>b)/g, "$<x>$1$&$'"); new RegExp("[" + "a-z".repeat(10) + "]", "v")`,
	`var s = "x"; for (var i = 0; i < 30; i++) s += s; s.split("x")`,
	"eval('var x' + 1 + ' = `${x1}`'); new Function('a', 'b', 'return a + b')(1, 2); with ({y: 1}) y",
	`JSON.parse('{"a":[1,{"b":null}]}', function (k, v) { return Array.isArray(v) ? v.concat(v) : v }); JSON.stringify({toJSON() { return this }}, null, 20)`,
	`var o = {}; Object.setPrototypeOf(o, new Proxy(o, {})); try { o.x } catch (e) {} label: for (;;) { try { break label } finally { continue label } }`,
	`new Date(8.64e15 + 1).toISOString(); (1e21).toFixed(100); (0.000001).toPrecision(100); (255).toString(36); parseFloat("1e400")`,
	`String.raw({raw: {length: 1e9}}); "ß".toUpperCase().normalize("NFKD").localeCompare("ss"); encodeURI("\ud800")`,
	`var m = new Map; m.set(m, m); for (var [k] of m) { m.delete(k); m.set({}, 1); if (m.size > 5) break } new Set([1]).union({size: 1e9, has() {}, keys() { return [][Symbol.iterator]() }})`,
	`Reflect.construct(function () {}, {length: 1e9}); Math.max.apply(null, {length: 2 ** 32}); (function f() { f.apply(null, arguments) })()`,
	`var x = 1; x = x = x++ + ++x ** 2 ?? (x &&= x ||= 3), [...[, x] = [1]] = "ab", {x = x, ...r} = {}`,
	`import("x").catch(() => {}); new.target; super.x`,
	`var t = new Float64Array(8); t.constructor = {[Symbol.species]: function () { return new Uint8Array(1) }}; try { t.slice() } catch (e) {} t.sort((a, b) => { t.buffer.transfer(); return 0 })`,
}

// FuzzRunScript runs arbitrary source under a 200ms time limit and a memory
// limit. The engine must neither panic nor run past its limits.
func FuzzRunScript(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	if files, _ := filepath.Glob("testdata/*.js"); len(files) > 0 {
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil && len(b) < 20000 {
				f.Add(string(b))
			}
		}
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 1<<16 {
			return
		}
		rt := New()
		rt.SetTimeLimit(200 * time.Millisecond)
		rt.SetMemoryLimit(512 << 20)
		rt.SetMaxCallDepth(2000)
		rt.SetRegExpStepLimit(2_000_000)
		done := make(chan error, 1)
		go func() {
			_, err := rt.RunScript("fuzz.js", src)
			if jerr := rt.RunJobsErr(); err == nil {
				err = jerr
			}
			done <- err
		}()
		select {
		case err := <-done:
			if err != nil && strings.Contains(err.Error(), "internal error") {
				t.Fatalf("internal error (recovered Go panic): %v\nsource: %q", err, src)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("script still running 10s after a 200ms time limit\nsource: %q", src)
		}
	})
}
