var o = { b: 1, a: 2, 1: "x", 0: "y", [Symbol("s")]: 3, "-1": 4, "01": 5 }; print(Object.keys(o).join(), JSON.stringify(o));
var d = {}; Object.defineProperty(d, "ro", { value: 1, enumerable: false }); d.ro = 2; print(d.ro, Object.keys(d).length, JSON.stringify(Object.getOwnPropertyDescriptor(d, "ro")));
(function () { "use strict"; try { d.ro = 3; } catch (e) { print(e.name); } })();
var fz = Object.freeze({ x: 1, nested: { y: 2 } }); fz.x = 5; fz.nested.y = 3; print(fz.x, fz.nested.y, Object.isFrozen(fz), Object.isSealed(fz), Object.isExtensible(fz));
var sl = Object.seal({ x: 1 }); sl.x = 2; sl.y = 3; delete sl.x; print(sl.x, sl.y, Object.isSealed(sl));
var acc = { _v: 1, get v() { return this._v * 10; }, set v(x) { this._v = x; } }; acc.v = 5; print(acc.v, JSON.stringify(Object.getOwnPropertyDescriptor(acc, "v").set !== undefined));
var proto = { greet() { return "hi " + this.name; } }; var child = Object.create(proto, { name: { value: "kid", enumerable: true } }); print(child.greet(), Object.getPrototypeOf(child) === proto, child.hasOwnProperty("greet"), "greet" in child);
print(Object.assign({}, { a: 1 }, null, { b: 2 }, "xy").b, JSON.stringify(Object.assign({}, "xy")));
print(JSON.stringify(Object.entries({ a: 1, b: [2] })), JSON.stringify(Object.fromEntries([["x", 1], ["y", 2]])));
print(Object.getOwnPropertyNames("abc").join(), Object.keys([4, 5]).join(), JSON.stringify(Object.values("hi")));
var arr = [1, 2, 3]; arr.length = 1; print(arr.length, arr[1], JSON.stringify(arr)); arr[5] = 6; print(arr.length, arr.join("-"));
var sparse = [1, , 3]; print(sparse.length, 1 in sparse, sparse.indexOf(undefined), sparse.findIndex(x => x === undefined), Object.keys(sparse).join());
var big = []; big[4294967294] = "max"; print(big.length); try { big.length = -1; } catch (e) { print(e.name); }
var nonIdx = []; nonIdx[4294967295] = "x"; print(nonIdx.length, Object.keys(nonIdx).join());
var sym = Symbol("desc"); var so = { [sym]: 1 }; print(sym.description, sym.toString(), Object.getOwnPropertySymbols(so).length, Symbol.for("k") === Symbol.for("k"), Symbol.keyFor(Symbol.for("k")));
print(Symbol.iterator in Array.prototype, typeof Symbol.asyncIterator, Object(sym) instanceof Symbol);
var getterCount = 0; var lazy = { get x() { getterCount++; return 1; } }; var { x: lx } = lazy; print(lx, getterCount);
var { a: { b: deep } = { b: "default" }, ...others } = { c: 3, d: 4 }; print(deep, JSON.stringify(others));
var [x1, [x2, x3] = [7, 8], ...xs] = [1, undefined, 3, 4]; print(x1, x2, x3, xs.join());
var sw1 = 1, sw2 = 2; [sw1, sw2] = [sw2, sw1]; print(sw1, sw2);
function fd({ a = 1, b } = {}, [c] = [9]) { return [a, b, c].join(); } print(fd(), fd({ b: 2 }, [3]));
var target = {}; ({ a: target.p, b: target["q"] } = { a: 1, b: 2 }); print(target.p, target.q);
try { var { nope } = null; } catch (e) { print(e.name); }
try { var [z] = {}; } catch (e) { print(e.name); }
print(JSON.stringify([..."ab", ...[1, 2], ...new Set([3])]), JSON.stringify({ ...{ a: 1 }, ...null, ...{ b: 2 }, ..."c" }));
function spreadArgs(...a) { return a.length; } print(spreadArgs(...[1, 2], 3, ...[]), Math.max(...[1, 5, 2]));
var proxy = new Proxy({}, { get(t, k) { return k === "magic" ? 42 : Reflect.get(t, k); }, has(t, k) { return k === "virtual"; }, set(t, k, v) { t[k] = v * 2; return true; }, ownKeys() { return ["v1", "v2"]; }, getOwnPropertyDescriptor(t, k) { return { value: k, enumerable: true, configurable: true }; }, deleteProperty(t, k) { print("delete", k); return true; } });
proxy.y = 5; print(proxy.magic, proxy.y, "virtual" in proxy, "y" in proxy, Object.keys(proxy).join(), delete proxy.y);
var fnProxy = new Proxy(function (a) { return a; }, { apply(t, th, args) { return "applied " + args.join(); }, construct(t, args) { return { constructed: args[0] }; } }); print(fnProxy(1, 2), new fnProxy(7).constructed, typeof fnProxy);
var rv = Proxy.revocable({}, {}); rv.revoke(); try { rv.proxy.x; } catch (e) { print(e.name); }
try { new Proxy(Object.freeze({ a: 1 }), { get() { return 2; } }).a; } catch (e) { print(e.name, "invariant"); }
print(Reflect.has({ a: 1 }, "a"), Reflect.ownKeys({ b: 1, [Symbol.iterator]: 0 }).length, Reflect.apply(Math.max, null, [1, 3]), Reflect.construct(Date, [0]).getTime(), Reflect.getPrototypeOf([]) === Array.prototype);
print(Reflect.defineProperty(Object.freeze({}), "x", { value: 1 }), Reflect.set(Object.freeze({ a: 1 }), "a", 2), Reflect.deleteProperty(Object.seal({ a: 1 }), "a"));
class RecvTest { get who() { return this.tag; } } print(Reflect.get(RecvTest.prototype, "who", { tag: "receiver" }));
var cyclic = {}; try { Object.setPrototypeOf(Object.prototype, cyclic); } catch (e) { print(e.name); } var c1 = {}, c2 = Object.create(c1); try { Object.setPrototypeOf(c1, c2); } catch (e) { print(e.name, "cycle"); }
print(Object.prototype.toString.call([]), Object.prototype.toString.call(null), Object.prototype.toString.call(function () { }), Object.prototype.toString.call(new Date(0)), Object.prototype.toString.call(/x/), Object.prototype.toString.call(arguments = undefined));
var tagged = { [Symbol.toStringTag]: "Custom" }; print(String(tagged), `${{ toString() { return "ts"; } }}`, `${{ valueOf() { return 1; }, toString() { return "2"; } }}`, { valueOf() { return 1; } } + 1);
var prim = { [Symbol.toPrimitive](hint) { return hint; } }; print(`${prim}`, prim + "", +prim === +prim);
print([1, 2] + [3], {} + [], typeof ({} + {}), [] + {}, [,] + [,,]);
var withProtoNull = Object.create(null); withProtoNull.k = 1; print("k" in withProtoNull, typeof withProtoNull.toString, Object.keys(withProtoNull).join());
var counterObj = { count: 0, inc() { this.count++; return this; } }; print(counterObj.inc().inc().count);
print(Object.is(Object.getOwnPropertyDescriptor(globalThis, "NaN").writable, false), "Infinity" in globalThis, typeof globalThis.undefined);
var numKeys = { 10: "a", 2: "b", z: "c", 1.5: "d" }; print(Object.keys(numKeys).join());
print(JSON.stringify(Object.getOwnPropertyDescriptors({ get a() { return 1; } })));
var o2 = { a: 1 }; Object.defineProperty(o2, "a", { enumerable: false }); for (var k in o2) print("enum", k); print(o2.propertyIsEnumerable("a"));
var inherits = Object.create({ inh: 1 }); inherits.own = 2; var ks = []; for (var k in inherits) ks.push(k); print(ks.join());
