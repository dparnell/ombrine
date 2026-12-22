// Inline-cache invalidation: results must track prototype mutations.
class A { m() { return "A"; } get g() { return "gA"; } }
class B extends A { }
class C extends B { }
var c = new C(), out = [];
function probe() { return c.m() + "/" + c.g + "/" + (c.x === undefined ? "-" : c.x); }
for (var i = 0; i < 3; i++) out.push(probe());
B.prototype.m = function () { return "B"; }; out.push(probe());
Object.defineProperty(B.prototype, "g", { get() { return "gB"; }, configurable: true }); out.push(probe());
delete B.prototype.m; out.push(probe());
delete B.prototype.g; out.push(probe());
A.prototype.x = 1; out.push(probe());
c.x = 2; out.push(probe());
delete c.x; out.push(probe());
Object.setPrototypeOf(B.prototype, { m() { return "P"; }, get g() { return "gP"; } }); out.push(probe());
Object.setPrototypeOf(c, A.prototype); out.push(probe());
Object.setPrototypeOf(c, null); try { probe(); } catch (e) { out.push(e.name); }
print(out.join(" "));
// dictionary-mode prototype (many properties)
var big = {}; for (var i = 0; i < 200; i++) big["p" + i] = i;
var mid = Object.create(big), leaf = Object.create(mid), r = [];
function rd() { return leaf.p150 + ":" + leaf.p3; }
for (var i = 0; i < 3; i++) r.push(rd());
big.p150 = "changed"; r.push(rd());
mid.p3 = "shadow"; r.push(rd());
delete big.p150; r.push(rd());
Object.defineProperty(big, "p3", { get() { return "getter"; } }); delete mid.p3; r.push(rd());
print(r.join(" "));
// add-property transitions vs prototype setters
function P() { } var objs = [];
function mk() { var o = new P(); o.v = 1; return o; }
for (var i = 0; i < 3; i++) objs.push(mk().v);
var setterHits = 0; Object.defineProperty(P.prototype, "v", { set(x) { setterHits++; }, get() { return "proto"; }, configurable: true });
objs.push(mk().v, setterHits);
delete P.prototype.v; objs.push(mk().v);
Object.defineProperty(P.prototype, "v", { value: "ro", writable: false, configurable: true }); objs.push(mk().v);
Object.preventExtensions(P.prototype); delete P.prototype.v; var fz = new P(); Object.preventExtensions(fz); fz.v = 5; objs.push(fz.v);
print(objs.join(" "));
// globals
var gv = 1; function readG() { return gv; } var gr = [readG()]; gv = 2; gr.push(readG());
Object.defineProperty(globalThis, "gacc", { get() { return "acc"; }, configurable: true }); function readA() { return gacc; } gr.push(readA()); delete globalThis.gacc; try { readA(); } catch (e) { gr.push(e.name); }
globalThis.gacc = "data"; gr.push(readA());
print(gr.join(" "));
// arrays and length
var arrs = []; function len(a) { return a.length; } arrs.push(len([1, 2]), len("abc"), len({ length: 7 }), len(Object.create([1, 2, 3])), len(Object.create({ length: 9 })), len(function (a, b) { }));
print(arrs.join(" "));
