// Calls many builtins with many argument combinations and prints a
// compact rendering of each result (or the thrown error's name).
function show(v, depth) {
  depth = depth || 0;
  if (v === null) return "null";
  switch (typeof v) {
    case "undefined": return "undef";
    case "number": return Object.is(v, -0) ? "-0" : String(v);
    case "string": return JSON.stringify(v);
    case "boolean": case "bigint": return String(v) + (typeof v === "bigint" ? "n" : "");
    case "symbol": return v.toString();
    case "function": return "fn:" + v.name;
  }
  if (depth > 2) return "...";
  if (Array.isArray(v)) return "[" + Array.prototype.map.call(v, x => show(x, depth + 1)).join(",") + "]" + (v.length !== Object.keys(v).length ? "#" + v.length : "");
  if (v instanceof RegExp) return String(v);
  if (v instanceof Error) return "Err:" + v.name;
  var keys = Object.keys(v);
  return "{" + keys.slice(0, 8).map(k => k + ":" + show(v[k], depth + 1)).join(",") + "}";
}
function attempt(f) { try { return show(f()); } catch (e) { return "!" + (e && e.name); } }
// Math results are implementation-approximated: compare 12 significant digits.
function approx(f) { return attempt(() => { var r = f(); return typeof r === "number" && isFinite(r) && r !== 0 ? +r.toPrecision(12) : r; }); }
var vals = [undefined, null, 0, -0, 1, -1, 1.5, NaN, Infinity, -Infinity, 2 ** 32, "", "abc", "2", " 12 ", true, false, [], [1, 2], {}, { valueOf() { return 3; } }, "a,b"];
var strMethods = ["at", "charAt", "charCodeAt", "codePointAt", "concat", "endsWith", "includes", "indexOf", "lastIndexOf", "localeCompare", "match", "normalize", "padEnd", "padStart", "repeat", "replace", "replaceAll", "search", "slice", "split", "startsWith", "substring", "substr", "toLowerCase", "toUpperCase", "trim", "trimStart", "trimEnd", "matchAll"];
var bases = ["Hello, World", "", "aXbXc", "ß😀ǅ"];
for (var m of strMethods) {
  var out = [];
  for (var b of bases) for (var a of vals) out.push(attempt(() => b[m](a)));
  for (var b of bases) out.push(attempt(() => b[m](1, 3)), attempt(() => b[m]("X", "-")), attempt(() => b[m](-2, -1)));
  print("String#" + m, out.join(" "));
}
var arrMethods = ["at", "concat", "copyWithin", "entries", "every", "fill", "filter", "find", "findIndex", "findLast", "findLastIndex", "flat", "flatMap", "includes", "indexOf", "join", "keys", "lastIndexOf", "map", "pop", "push", "reduce", "reduceRight", "reverse", "shift", "slice", "some", "sort", "splice", "unshift", "values", "with", "toReversed", "toSorted", "toSpliced"];
var mk = [() => [3, 1, 2], () => [], () => [1, , 3], () => ["b", undefined, "a", null], () => [[1, [2]], [3]]];
var fns = [x => x, x => !x, (a, b) => (a > b ? 1 : a < b ? -1 : 0), (acc, x) => String(acc) + String(x)];
for (var m of arrMethods) {
  var out = [];
  for (var k of mk) {
    for (var a of vals.slice(0, 14)) out.push(attempt(() => { var arr = k(); var r = arr[m](a); return [r && typeof r.next === "function" ? [...r] : r, arr]; }));
    for (var f of fns) out.push(attempt(() => { var arr = k(); var r = arr[m](f); return [r && typeof r.next === "function" ? [...r] : r, arr]; }));
    out.push(attempt(() => { var arr = k(); return [arr[m](1, 2), arr]; }), attempt(() => { var arr = k(); return [arr[m](-1, 0, "x"), arr]; }));
  }
  print("Array#" + m, out.join(" "));
}
var numMethods = ["toString", "toFixed", "toExponential", "toPrecision"];
var nums = [0, -0, 1, -1.5, 123.456, 1e21, 1e-7, 0.000001, 2 ** 53, NaN, Infinity, 255, 0.5, 1.45, 2.5, 1.005, 123456789];
for (var m of numMethods) {
  var out = [];
  for (var n of nums) for (var a of [undefined, 0, 1, 2, 5, 10, 16, 20, 36, 37, -1, 100, 101]) out.push(attempt(() => n[m](a)));
  print("Number#" + m, out.join(" "));
}
var mathFns = ["abs", "acos", "acosh", "asin", "asinh", "atan", "atanh", "cbrt", "ceil", "clz32", "cos", "cosh", "exp", "expm1", "floor", "fround", "log", "log1p", "log10", "log2", "round", "sign", "sin", "sinh", "sqrt", "tan", "tanh", "trunc"];
for (var m of mathFns) print("Math." + m, vals.map(a => approx(() => Math[m](a))).join(" "), [0.5, -0.5, 2.5, -2.5, 1e-300, 0.1, 100, 1e300, Math.PI, Math.E].map(a => approx(() => Math[m](a))).join(" "));
for (var m of ["atan2", "pow", "max", "min", "hypot", "imul"]) { var out = []; for (var a of vals.slice(0, 12)) for (var b of [0, -0, 1, -1, 2, 0.5, NaN, Infinity, -Infinity]) out.push(approx(() => Math[m](a, b))); print("Math." + m, out.join(" ")); }
var objStatics = ["keys", "values", "entries", "getOwnPropertyNames", "getPrototypeOf", "isFrozen", "isSealed", "isExtensible", "freeze", "fromEntries", "getOwnPropertyDescriptors"];
for (var m of objStatics) print("Object." + m, vals.map(a => attempt(() => { var r = Object[m](a); return r === Object.prototype ? "OP" : r === Array.prototype ? "AP" : r === String.prototype ? "SP" : r === Number.prototype ? "NP" : r === Boolean.prototype ? "BP" : r; })).join(" "));
print("conv", vals.map(a => attempt(() => [Number(a), String(a), Boolean(a), parseInt(a), parseFloat(a), isNaN(a), a == 0, a == "", a === a, +a, a + 1, a + "", -a, ~a, a | 0, a >>> 0, typeof a])).join(" "));
var cmp = []; for (var a of vals) for (var b of vals) cmp.push((a == b ? "1" : "0") + (a < b ? "1" : "0") + (a >= b ? "1" : "0")); print("cmp", cmp.join(""));
print("json", vals.map(a => attempt(() => JSON.stringify(a))).join(" "), ["1", "-0", "1e5", '"\\u00e9"', "[1,[2]]", '{"a":{}}', "tru", "01", "1.", ".1", '"\t"', "[,]", '{"a":1,}', " \n1\t "].map(s => attempt(() => JSON.parse(s))).join(" "));
var dates = [0, 1e12, -1e12, 8.64e15, -8.64e15, 951782400000, 1709208000000];
print("date", dates.map(t => { var d = new Date(t); return [d.toISOString(), d.getUTCDay(), d.getUTCHours(), d.toUTCString(), JSON.stringify(d)].join("/"); }).join(" "));
print("dateparse", ["2020-01-01", "2020-01-01T10:00:00Z", "2020-01-01T10:00:00.123+02:00", "+002020-01-01T00:00:00Z", "2020-13-01", "Thu, 01 Jan 1970 00:00:00 GMT", "1970-01-01T00:00:00.000Z", "2020", "2020-06", "garbage"].map(s => Date.parse(s)).join(" "));
print("utc", [[2020], [2020, 0], [2020, 11, 31, 23, 59, 59, 999], [99, 0], [-1, 0], [275760, 8, 13], [275760, 8, 14], [2020, 1, 30]].map(a => Date.UTC(...a)).join(" "));
