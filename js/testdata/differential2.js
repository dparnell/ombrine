function show(v, depth) {
  depth = depth || 0;
  if (v === null) return "null";
  switch (typeof v) {
    case "undefined": return "undef";
    case "number": return Object.is(v, -0) ? "-0" : String(v);
    case "string": return JSON.stringify(v);
    case "boolean": return String(v);
    case "bigint": return v + "n";
    case "symbol": return v.toString();
    case "function": return "fn:" + v.name;
  }
  if (depth > 2) return "...";
  if (ArrayBuffer.isView(v) && !(v instanceof DataView)) return v.constructor.name + "[" + Array.prototype.map.call(v, x => show(x)).join(",") + "]";
  if (Array.isArray(v)) return "[" + Array.prototype.map.call(v, x => show(x, depth + 1)).join(",") + "]" + (v.groups ? "g" + show(v.groups, depth + 1) : "") + (v.index !== undefined ? "@" + v.index : "");
  if (v instanceof Error) return "Err:" + v.name;
  return "{" + Object.keys(v).slice(0, 8).map(k => k + ":" + show(v[k], depth + 1)).join(",") + "}";
}
function attempt(f) { try { return show(f()); } catch (e) { return "!" + (e && e.name); } }
var patterns = [/a*/, /a*?/, /(a)|(b)/, /(?:ab)+/, /^$/, /\b\w+\b/g, /(\d{1,3})(?=(\d{3})+$)/g, /[^\s,]+/g, /(?<w>\w)\k<w>/, /x(?=y)/, /(?<!a)b/, /\u{61}/u, /./gsu, /[\uD83D\uDE00]/, /[\uD83D\uDE00]/u, /^\p{Lu}/u, /a{2}/, /a{,2}/, /\1(a)/, /(a)?b\1/, /(?:a|ab)(?:c|bcd)(d*)/, /[a-z]+/i, /\cA/, /[\-\]]/, /\k<x>/, /[^]/, /$^/m, /^\d+$/m, /(?=(a+))a*b\1/, /(.)\1{2,}/, /ab|cd|/];
var inputs = ["", "a", "aaa", "ab", "abab", "b", "aaab", "1234567", "x y,z", "xy", "ab cb", "😀", "A", "aa", "bb", "abcd", "abbcd", "\n", "1\n22", "baaabac", "zzz"];
for (var re of patterns) {
  var out = [];
  for (var s of inputs) { re.lastIndex = 0; out.push(attempt(() => re.exec(s)), attempt(() => s.replace(re, "[$&|$1]")), attempt(() => s.split(re))); }
  print(String(re), out.join(" "));
}
for (var re of [/a/g, /a/y, /a/gy, /(?:)/g, /(?:)/gu]) { var out = []; for (var s of ["", "aba", "aab", "😀a"]) out.push(attempt(() => s.match(re)), attempt(() => [...s.matchAll(new RegExp(re.source, re.flags + (re.global ? "" : "g")))].map(m => m.index)), attempt(() => s.replace(re, "-")), attempt(() => s.search(re))); print("flags", String(re), out.join(" ")); }
var TA = [Int8Array, Uint8Array, Uint8ClampedArray, Int16Array, Uint16Array, Int32Array, Uint32Array, Float32Array, Float64Array];
var srcVals = [0, -1, 1.5, -1.5, 255.5, 256, -129, 65535, 2 ** 31, 2 ** 32 + 1, NaN, Infinity, -Infinity, "7", true];
for (var T of TA) {
  var out = [attempt(() => new T(srcVals))];
  var t = () => new T([5, 1, 4, 2, 3]);
  out.push(attempt(() => t().sort()), attempt(() => t().reverse()), attempt(() => t().fill(9, 1, 3)), attempt(() => t().subarray(1, -1)), attempt(() => t().slice(-2)), attempt(() => t().map(x => x * 100)), attempt(() => t().filter(x => x & 1)), attempt(() => t().indexOf(4)), attempt(() => t().includes(NaN)), attempt(() => t().join("|")), attempt(() => t().at(-1)), attempt(() => t().copyWithin(0, 3)), attempt(() => t().toSorted((a, b) => b - a)), attempt(() => t().with(0, 77)), attempt(() => { var a = t(); a.set([8, 9], 3); return a; }), attempt(() => { var a = t(); a.set([8, 9], 4); return a; }), attempt(() => new T(t().buffer, T.BYTES_PER_ELEMENT, 2)), attempt(() => new T(new ArrayBuffer(7))), attempt(() => T.from("123")), attempt(() => T.of(1, 2)), attempt(() => Object.keys(t())), attempt(() => { var a = t(); a[10] = 1; a["-0"] = 1; a.foo = 2; return [a.length, a[10], Object.keys(a)]; }));
  print(T.name, out.join(" "));
}
var dv = new DataView(new ArrayBuffer(16));
var dvOut = [];
for (var [g, s] of [["Int8", "setInt8"], ["Uint8", "setUint8"], ["Int16", "setInt16"], ["Uint16", "setUint16"], ["Int32", "setInt32"], ["Uint32", "setUint32"], ["Float32", "setFloat32"], ["Float64", "setFloat64"]]) {
  for (var v of [-1, 1.5, 300, 2 ** 40, NaN]) for (var le of [false, true]) { dv[s](0, v, le); dvOut.push(attempt(() => dv["get" + g](0, le)), attempt(() => dv["get" + g](0, !le))); }
}
dvOut.push(attempt(() => dv.getInt32(14)), attempt(() => dv.getInt8(-1)), attempt(() => new DataView(new ArrayBuffer(4), 5)));
dv.setBigInt64(0, -2n); dvOut.push(attempt(() => dv.getBigUint64(0)), attempt(() => dv.getBigInt64(0, true)));
print("DataView", dvOut.join(" "));
var objOps = [];
var o = {}; Object.defineProperty(o, "x", { get() { return 1; }, configurable: true }); objOps.push(attempt(() => Object.getOwnPropertyDescriptor(o, "x").set), attempt(() => { "use strict"; o.x = 2; }), attempt(() => Object.defineProperty(o, "x", { value: 5 }).x), attempt(() => Object.getOwnPropertyDescriptor(o, "x")));
var nc = Object.defineProperty({}, "k", { value: 1 }); objOps.push(attempt(() => Object.defineProperty(nc, "k", { value: 2 })), attempt(() => Object.defineProperty(nc, "k", { value: 1 }).k), attempt(() => Object.defineProperty(nc, "k", { get() { } })), attempt(() => delete nc.k), attempt(() => Reflect.deleteProperty(nc, "k")));
var arrO = [1, 2, 3]; objOps.push(attempt(() => Object.defineProperty(arrO, "length", { value: 1 })), attempt(() => Object.defineProperty(arrO, "length", { writable: false }) && (arrO.push(4), 1)), attempt(() => arrO), attempt(() => Object.defineProperty([], "length", { value: -1 })), attempt(() => Object.defineProperty([1, 2], "5", { value: 1 }).length));
var sealedArr = Object.seal([1, 2]); objOps.push(attempt(() => { sealedArr.length = 0; return sealedArr; }), attempt(() => sealedArr.pop()), attempt(() => Object.freeze([1]).push(2)));
objOps.push(attempt(() => Object.keys(Object.create({ a: 1 }, { b: { value: 2, enumerable: true }, c: { value: 3 } }))), attempt(() => Object.assign([1, 2], [3])), attempt(() => JSON.stringify(Object.entries([7, 8]))), attempt(() => Object.getOwnPropertyNames(function f(a) { }).filter(k => k !== "arguments" && k !== "caller").sort()), attempt(() => Object.getOwnPropertyNames(class { static s() { } }).sort()), attempt(() => Object.getOwnPropertyNames((() => { })).sort()), attempt(() => Reflect.ownKeys([1]).map(String)));
objOps.push(attempt(() => Object.getOwnPropertyNames("ab")), attempt(() => Object.getOwnPropertyDescriptor("ab", 0)), attempt(() => Object.getOwnPropertyDescriptor("ab", "length")), attempt(() => { "use strict"; var s = new String("ab"); s[0] = "x"; }), attempt(() => { var s = new String("ab"); s[5] = "x"; return Object.keys(s); }));
print("objOps", objOps.join(" "));
var proxLog = []; var handler = new Proxy({}, { get(t, trap) { return (...args) => { proxLog.push(trap); return Reflect[trap](...args); }; } });
var P = new Proxy({ a: 1, b: [2] }, handler);
P.c = 3; P.a; "a" in P; delete P.c; Object.keys(P); for (var k in P) { } JSON.stringify(P); Object.assign({}, P); ({ ...P }); Object.getPrototypeOf(P); Object.isExtensible(P); Object.freeze(P);
print("proxy traps", proxLog.join(","));
var arrProxLog = []; var ah = new Proxy({}, { get(t, trap) { return (...args) => { arrProxLog.push(trap + (typeof args[1] === "string" ? ":" + args[1] : "")); return Reflect[trap](...args); }; } });
var AP = new Proxy([1, 2, 3], ah); AP.push(4); AP.slice(1); Array.prototype.reverse.call(AP); AP.includes(2); [...AP];
print("array proxy traps", arrProxLog.join(","));
