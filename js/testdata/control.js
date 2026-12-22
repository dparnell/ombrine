function* g1() { try { yield 1; return 2; } finally { yield 3; } }
print(JSON.stringify([...g1()]), JSON.stringify(Array.from(g1())));
var it = g1(); print(JSON.stringify([it.next(), it.next(), it.next(), it.next()]));
function* g2() { for (let i = 0; i < 3; i++) { try { if (i === 1) continue; yield i; } finally { yield "f" + i; } } }
print([...g2()].join());
function* g3() { outer: for (const a of [1, 2]) { for (const b of [1, 2]) { if (b === 2) continue outer; yield a + "" + b; } } }
print([...g3()].join());
function* g4() { var x = yield* (function* () { var y = yield "inner"; return "ret:" + y; })(); yield x; }
var i4 = g4(); print(i4.next().value, i4.next("Y").value);
function* g5() { try { yield 1; } catch (e) { yield "caught " + e; } finally { print("g5 finally"); } }
var i5 = g5(); i5.next(); print(i5.throw("E").value); print(JSON.stringify(i5.next()));
var i6 = g5(); print(JSON.stringify(i6.return(5)));
try { var i7 = g5(); i7.throw("early"); } catch (e) { print("early throw:", e); }
function* g8() { yield* { [Symbol.iterator]() { return { i: 0, next() { return { value: this.i++, done: this.i > 2 }; }, return(v) { print("inner return"); return { value: v, done: true }; } }; } }; }
var i8 = g8(); i8.next(); print(JSON.stringify(i8.return("R")));
for (const [k, v] of Object.entries({ a: 1, b: 2 })) print(k, v);
for (const { x, y = 9 } of [{ x: 1 }, { x: 2, y: 3 }]) print(x, y);
for (var [a, b] = [1, 2]; a < 3; a++) print("for-destr", a, b);
try { throw { code: 7, info: [1, 2] }; } catch ({ code, info: [first] }) { print(code, first); }
var res = []; for (let i = 0; i < 3; i++) { switch (i) { case 0: res.push("zero"); continue; case 1: res.push("one"); break; default: res.push("other"); } res.push("after" + i); } print(res.join());
var obj = { base: "B", method() { return [1].map(() => this.base + super.toString.name); } }; print(obj.method()[0]);
class Base { greet() { return "base"; } static sgreet() { return "sbase"; } get val() { return 10; } set val(v) { this._v = v; } }
class Derived extends Base { greet() { const f = () => super.greet(); return f() + "+derived"; } static sgreet() { return (() => super.sgreet())() + "+s"; } get val() { return super.val * 2; } set val(v) { super.val = v + 1; } }
var dd = new Derived(); dd.val = 5; print(dd.greet(), Derived.sgreet(), dd.val, dd._v);
function outerArgs() { return (() => arguments[0] + arguments.length)(); } print(outerArgs(10, 20));
function NT() { return (() => new.target === NT)(); } print(new NT() instanceof NT, NT());
function evalThis() { return (() => eval("this.tag"))(); } print(evalThis.call({ tag: "evaled this" }));
class Fields { name = "F"; arrow = () => this.name; static sf = () => this.name; } var ff = new Fields(); var arr = ff.arrow; print(arr(), Fields.sf());
class AsyncSup extends Base { async greet() { await null; return super.greet() + " async"; } } new AsyncSup().greet().then(v => print(v));
print([...new Map([[1, 2]])].join(), [...new Set([1, 1, 2])].join(), [..."ab"].join(), [...(function* () { yield 1; yield 2; })()].join());
var closeLog = []; var iterable = { [Symbol.iterator]() { var n = 0; return { next() { return { value: n++, done: false }; }, return() { closeLog.push("closed"); return {}; } }; } };
var [d1, d2] = iterable; for (var v of iterable) { if (v > 1) break; } try { for (var v of iterable) throw 1; } catch (e) { } print(d1, d2, closeLog.join());
print(2 ** 3 ** 2, (-2) ** 2, (2 ** -1).toString());
var getObj = { get: 1, set: 2, get get2() { return "g"; }, static: 3, async: 4, await: 5, yield: 6, let: 7 }; print(Object.keys(getObj).join(), getObj.get2);
var x = 0; for (var i = 0, j = 10; i < j; i++, j--) x++; print(x);
var s = 0; var fnArr = []; for (let i = 0; i < 3; i++) { fnArr.push(function () { return i; }); } for (const f of fnArr) s += f(); print(s);
var keys = []; for (const k in { a: 1, b: 2 }) { keys.push(() => k); } print(keys.map(f => f()).join());
var lbl = ""; a: b: for (var q = 0; q < 2; q++) { lbl += q; if (q === 0) continue a; break b; } print(lbl);
function fact(n) { return n <= 1 ? 1n : BigInt(n) * fact(n - 1); } print(fact(25));
var deep = { a: { b: { c: { d: "deep" } } } }; var { a: { b: { c: { d: dv } } } } = deep; print(dv, deep?.a?.["b"]?.c.d, deep.x?.y.z.w);
var count = 0; var lazy = { get v() { count++; return null; } }; lazy.v?.foo.bar; print(count);
print(((x, y) => { "use strict"; return typeof this; })(), (function () { return (() => typeof this)(); }).call(5));
print([1, 2, 3].reduce((acc, cur, idx, src) => acc + cur * idx + src.length, 0));
var o2 = { a: 1, b: { c: 2 } }; var copy = structuredCopy(o2); copy.b.c = 3; print(o2.b.c); function structuredCopy(v) { return JSON.parse(JSON.stringify(v)); }
var sym = Symbol("k"); var so = { [sym]: "symval", regular: 1 }; print(so[sym], Object.keys(so).join(), JSON.stringify(so), Object.getOwnPropertySymbols(so)[0] === sym);
print(String(function () { /* comment */ return 1; }).includes("comment"), (x => x * 2).toString(), (async (a) => { }).toString(), (function* gen() { }).toString());
print(Object.getOwnPropertyNames(class { constructor() { } m() { } static s() { } }.prototype).join());
print([10, 1, 3].sort().join(), [10, 1, 3].sort((a, b) => a - b).join(), ["B", "a", "C"].sort((a, b) => a.toLowerCase() < b.toLowerCase() ? -1 : 1).join());
var cnt = 0; var arrLike = { length: 3, get 0() { cnt++; return "a"; }, 1: "b", 2: "c" }; print(Array.from(arrLike).join(""), Array.prototype.slice.call(arrLike).join(""), cnt);
