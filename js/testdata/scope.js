// var/let/const, TDZ, closures, hoisting
print(typeof hoisted, hoisted());
function hoisted() { return "h"; }
var v1 = 1; { var v1 = 2; } print(v1);
let l1 = 1; { let l1 = 2; print(l1); } print(l1);
try { print(tdz); let tdz = 1; } catch (e) { print(e.name, e.message); }
try { const c = 1; c = 2; } catch (e) { print(e.name, e.message); }
var fns = []; for (var i = 0; i < 3; i++) fns.push(() => i); print(fns.map(f => f()).join());
fns = []; for (let i = 0; i < 3; i++) fns.push(() => i); print(fns.map(f => f()).join());
fns = []; for (let i = 0; i < 3; i++) { fns.push(() => i); i++; } print(fns.map(f => f()).join());
fns = []; for (const k in {a:1, b:2}) fns.push(() => k); print(fns.map(f => f()).join());
fns = []; for (const k of [7, 8]) fns.push(() => k); print(fns.map(f => f()).join());
function counter() { let n = 0; return { inc: () => ++n, get: () => n }; }
var c1 = counter(), c2 = counter(); c1.inc(); c1.inc(); c2.inc(); print(c1.get(), c2.get());
(function () { var x = 1; function inner() { return x; } x = 2; print(inner()); })();
print((function () { return typeof arguments; })(), (() => typeof this)());
function args() { return arguments.length + ":" + Array.prototype.join.call(arguments, "-"); }
print(args(1, 2, 3));
function sloppyArgs(a) { arguments[0] = 9; return a; } print(sloppyArgs(1));
function defaults(a, b = a + 1, ...rest) { return [a, b, rest.length].join(); } print(defaults(1), defaults(1, 5, 6, 7), defaults.length);
var self = function fact(n) { return n <= 1 ? 1 : n * fact(n - 1); }; print(self(5));
switch (3) { case 1: print("one"); case 3: print("three"); case 4: print("four"); break; default: print("def"); }
switch ("x") { default: print("d"); case "y": print("y"); }
{ function blockFn() { return "block"; } } print(typeof blockFn);
let shadow = "outer"; function readShadow() { return shadow; } { let shadow = "inner"; print(readShadow()); }
print(eval("1 + 2"), eval("var evalVar = 5; evalVar"), typeof evalVar);
(function () { eval("var local = 3"); print(local); })();
(function () { "use strict"; eval("var strictLocal = 3"); print(typeof strictLocal); })();
var geval = eval; (function () { var q = 1; print(geval("typeof q")); })();
with ({ wx: 5 }) { print(wx); }
var obj = { wy: 1 }; with (obj) { wy = 2; } print(obj.wy);
print(new Function("a", "b", "return a * b")(3, 4));
label1: { print("in"); break label1; print("never"); } print("out");
outer: while (true) { do { break outer; } while (true); } print("broke");
var cnt = 0; loop: for (var a = 0; a < 3; a++) { for (var b = 0; b < 3; b++) { if (b === 1) continue loop; cnt++; } } print(cnt);
