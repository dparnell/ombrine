var bad = [
  "let a; let a;", "const c;", "let let = 1;", "'use strict'; var eval = 1;", "'use strict'; arguments = 1;", "'use strict'; with (a) {}",
  "'use strict'; delete x;", "'use strict'; 010", "'use strict'; '\\08'", "function f(a, a) { 'use strict'; }", "(a, a) => 1", "class A { constructor() {} constructor() {} }",
  "class A { #x; #x; }", "class A { m() { this.#y } }", "this.#z", "break;", "continue;", "L: L: ;", "x: while(1) { (function(){ break x; }) }", "return 1",
  "yield 1; function* g() { var yield; }", "async function f() { var await; }", "function* g() { yield\n* 1 }", "new.target", "super.x", "class A { constructor() { super(); } }",
  "({ a: 1 } = 1)", "[a] += 1", "1 = 2", "a++ = 1", "++a++", "for (let x of [], []) ;", "for (const x = 1 of []) ;", "for (let [a] = 1 in {}) ;", "if (1) function f() {} else ;  'use strict'; if (1) class C {}",
  "a => { 'use strict'; }; (b = 1) => { 'use strict'; }", "function f(...a,) {}", "function f(...a = 1) {}", "({ get x(a) {} })", "({ set x() {} })", "({ m() { super(); } })",
  "async () => await", "async function f() { function g() { await 1 } }", "for await (x of y) ;", "let [a, ...b,] = c;", "({...a,} = b)", "class A extends B, C {}", "/(?<a>.)(?<a>.)/",
  "/a/gg", "/[/", "`${`", "'\\u{110000}'", "0b2", "0o8", "1_", "1__0", "0_1", "08_0", "1n.5", "01n", ".5n", "import x from 'y'", "export var x",
  "label: function* g() {}", "while (1) function f() {}", "'use strict'; label: function f() {}", "let\nlet = 1", "class A { static prototype() {} }", "class A { get constructor() {} }",
  "class A { #constructor() {} }", "a?.b = 1", "a?.b++", "new a?.b", "a?.`x`", "async (x) \n => x", "(async function await() {})", "function* yield() { 'use strict' }", "({ __proto__: 1, __proto__: 2 })",
  "try {} catch ([a, a]) {}", "try {} catch (e) { let e; }", "switch (1) { case 1: let a; case 2: let a; }", "label: { label: ; }", "x = { a, b } = 1; ({ a: 1, b } = 1)", "var a\\u0020b",
  "\\u0069f (1) ;", "class C { static { return } }", "class C { static { await } }", "class C { static { arguments } }", "class C { x = arguments }", "0++", "delete this.#x; class A { #x; m() { delete this.#x } }",
];
var results = [];
for (var src of bad) { try { new Function(src); results.push("OK:" + src); } catch (e) { try { eval("(function(){" + src + "\n})"); results.push("OK2:" + src); } catch (e2) { results.push(e2.name); } } }
var counts = {}; results.forEach(r => counts[r] = (counts[r] || 0) + 1); print(JSON.stringify(counts));
results.forEach(r => { if (r.startsWith("OK")) print(r); });
var good = [
  "var yield = 1;", "var await = 1;", "let async = 1; async\nfunction f() {}", "a\n++b", "var let = 1;", "({ get: 1, set: 2, async: 3, static: 4 })", "x = { if: 1, class: 2 }.class",
  "for (let in {}) ;", "if (1) function f() {}", "label: function f() {}", "({ __proto__: 1, ['__proto__']: 2 })", "a?.b.c?.(d)?.[e]", "class A { static async *[Symbol.iterator]() {} get #p() { return 1 } static #s; }",
  "async function f() { for await (const x of y) ; }", "(function* () { yield* yield; })", "`a${b}c${`nested${d}`}`", "/(?<a>x)\\k<a>/u", "a ??= b ||= c &&= d", "x = 1_000_000n + 0x1_Fn",
  "label: { break label; }", "class A { 'constructor'() {} }", "html: <!-- x\n1", "({ async *m() {} })", "new new X()()", "(a, b, ...c) => 1", "async x => x", "async (x) => await x",
  "class A { static { var await2; } }", "class A extends (B, C) {}", "let { a = 1, b: { c } = {}, ...d } = {};", "switch (1) { case 1: { let a; } case 2: { let a; } }",
];
for (var src of good) { try { new Function(src); } catch (e) { print("FAIL good:", src, e.message); } }
print("done");
