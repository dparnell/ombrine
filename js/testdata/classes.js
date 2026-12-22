class A {
  #priv = 1; static #sp = 10; pub = this.#priv + 1; static count = 0;
  constructor(x) { this.x = x; A.count++; }
  get priv() { return this.#priv; } set priv(v) { this.#priv = v; }
  #m() { return "pm" + this.x; } callM() { return this.#m(); }
  static sp() { return A.#sp; } static { A.init = "static block"; }
  has(o) { return #priv in o; }
  toString() { return `A(${this.x})`; }
  ["comp" + "uted"]() { return "c"; }
  *gen() { yield 1; yield 2; }
  async am() { return 5; }
}
var a = new A(3); print(a.x, a.pub, a.priv, a.callM(), A.sp(), A.init, A.count, String(a), a.computed(), [...a.gen()].join());
a.priv = 7; print(a.priv, a.has(a), a.has({}));
class B extends A { constructor() { super(9); this.y = super.toString(); } toString() { return "B:" + super.toString(); } static sp() { return "B" + super.sp(); } }
var b = new B(); print(b.x, b.y, String(b), B.sp(), b instanceof A, Object.getPrototypeOf(B) === A, A.count);
try { A(); } catch (e) { print(e.name); }
try { class C extends B { constructor() { this.x = 1; } } new C(); } catch (e) { print(e.name); }
try { a.callM.call({}); } catch (e) { print(e.name); }
class D extends Array { sum() { return this.reduce((a, b) => a + b, 0); } }
var d = new D(); d.push(1, 2, 3); print(d.length, d.sum(), d instanceof Array, Array.isArray(d), d.map(x => x * 2) instanceof D);
class E extends Error { constructor(m) { super(m); this.name = "E"; } }
var e = new E("boom"); print(e.message, e.name, e instanceof Error, String(e), e.stack.split("\n")[0]);
class F { static create() { return new this(); } who() { return "F"; } } class G extends F { who() { return "G"; } } print(G.create().who());
var Anon = class { }; print(Anon.name, (class Named { }).name, A.name, A.prototype.constructor === A);
class Getters { static get s() { return "sg"; } get [Symbol.toStringTag]() { return "GT"; } } print(Getters.s, String(new Getters()));
function OldStyle(v) { this.v = v; } OldStyle.prototype.get = function () { return this.v; }; class New extends OldStyle { constructor() { super(4); } } print(new New().get());
class Fields { a = 1; b = this.a + 1; ["c"] = 3; static d = 4; e; } var f = new Fields(); print(f.a, f.b, f.c, Fields.d, "e" in f, f.e);
class Acc { static #count = 0; static inc() { return ++Acc.#count; } } Acc.inc(); print(Acc.inc());
class Base2 { constructor() { this.init(); } init() { this.v = "base"; } } class Der2 extends Base2 { v2 = "field"; init() { this.v = "der"; } } var dd = new Der2(); print(dd.v, dd.v2);
print(typeof class { }, Object.getOwnPropertyNames(A.prototype).sort().join());
class NT { constructor() { this.nt = new.target === NT; } } class NT2 extends NT { } print(new NT().nt, new NT2().nt);
var obj = { __proto__: { inherited: 1 }, own: 2, method() { return super.inherited; } }; print(obj.inherited, obj.method(), Object.keys(obj).join());
class Priv { #x = 1; static check(o) { try { return o.#x; } catch (e) { return e.constructor.name; } } } print(Priv.check(new Priv()), Priv.check({}));
class AsyncG { async *ag() { yield 1; yield 2; } } (async () => { var r = []; for await (const v of new AsyncG().ag()) r.push(v); print("ag", r.join()); })();
a.am().then(v => print("am", v));
