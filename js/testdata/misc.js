var o = { v: 1, m() { return this && this.v; } };
print((o.m)(), (o?.m)(), o.m?.(), (0, o.m)() === undefined);
var log = []; var obj2 = { get a() { log.push("get a"); return { b: () => log.push("call b") }; } }; obj2.a.b(); obj2?.a?.b(); print(log.join());
function tag(strings, ...vals) { return strings.raw.join("|") + "#" + vals.join(","); } print(tag`a\n${1}b${2}`, tag``);
print(`multi
line`.length, `\u{41}\x42`, String.raw`\u{41}`);
var i = 0; var arr = [i++, i++, i++]; print(arr.join(), i);
var x = 1; { let x = 2; { let x = 3; print(x); } print(x); } print(x);
print([1, 2, 3].map((x) => x * 2).filter(Boolean).length, [0, "", null, undefined, NaN, false, 1].filter(Boolean).length);
var getset = { _x: 0, get x() { return this._x; }, set x(v) { this._x = v * 2; } }; getset.x += 5; getset.x++; print(getset.x);
print(((a, b = a * 2, [c] = [b + 1]) => a + b + c)(1));
print((function () { return arguments.length; })(...[1, 2], ...[3]), Math.min(...[]), [...[], ...[1]].length);
var fnExpr = function inner() { return typeof inner; }; print(fnExpr(), typeof inner);
var counter = (() => { let c = 0; return () => ++c; })(); counter(); print(counter());
print(typeof (() => {}), typeof function* () {}, typeof async function () {}, typeof class {}, typeof Symbol(), typeof 1n);
print([1, 2, 3].indexOf(2) !== -1 ? "found" : "missing", null ?? undefined ?? 0 ?? 1);
var { length } = "hello"; print(length);
var [first, , third = "def", ...others] = "abcde"; print(first, third, others.join(""));
var sum = 0; for (var k in [10, 20, 30]) sum += Number(k); print(sum);
var props = []; for (var p in { a: 1, get b() { return 2; } }) props.push(p); print(props.join());
var str = ""; for (const ch of "héllo") str = ch + str; print(str);
var en = Object.entries({ a: 1, b: 2 }).map(([k, v]) => `${k}=${v}`).join("&"); print(en);
print(Array.from(new Set("mississippi")).join(""), [...new Map([["a", 1]]).entries()][0].join(":"));
print(new Array(5).join("ab"), Array.apply(null, Array(3)).map((_, i) => i).join(), [, ,].length);
label: for (const a of [1, 2]) { for (const b of [1, 2]) { if (b === 2) continue label; print("ab", a, b); } }
var r = []; for (let i = 0, j = 10; i < j; i += 3, j -= 3) r.push(i + ":" + j); print(r.join());
var w = 0; while (w < 5) { w++; if (w === 3) continue; if (w === 5) break; } print(w);
var d = 0; do d++; while (d < 3); print(d);
switch (typeof null) { case "object": print("null is object"); break; default: print("?"); }
function hoistTest() { return inner(); function inner() { return "hoisted inner"; } } print(hoistTest());
print((function () { if (true) { function blockScoped() { return 1; } } return typeof blockScoped; })());
print((() => { try { return "try"; } finally { log.push("finally ran"); } })(), log[log.length - 1]);
var objLit = { "quoted key": 1, 42: "num", [`tmpl${1}`]: "t", true: "bool" }; print(objLit["quoted key"], objLit[42], objLit.tmpl1, objLit.true);
print(0.1 + 0.2 === 0.3, Math.abs(0.1 + 0.2 - 0.3) < Number.EPSILON, 9007199254740993, 0.000001, 1e-7, 123e20, 123e19);
print(1 / 3 * 3, 2 ** 0.5, 10 % 3.5, -0 + 0, 0 * -1, Math.round(-0.4), String(Math.round(-0.4)), (-0).toFixed(1));
print((1234.5678).toFixed(2), (0.000123).toExponential(1), (1e-10).toString(), (123.456).toString(2).slice(0, 20), (2 ** 31).toString(32));
print(Number.MAX_SAFE_INTEGER + 2, -Number.MAX_VALUE * 2, 4.35 * 100, 1.1 * 3, 5e-324 / 2, 2 ** 1023 * 2);
print(parseFloat("1.7976931348623159e308"), 1.7976931348623157e308, 2.2250738585072014e-308, 4.9e-324, 0.1 ** 20);
var dateObj = new Date(2024, 0, 31); dateObj.setMonth(1); print(dateObj.getMonth(), dateObj.getDate());
print(new Date(Date.UTC(2000, 0, 1)).getUTCDay(), new Date("2024-02-29T12:00:00.000Z").toISOString(), new Date(0).toJSON(), isNaN(new Date("garbage")));
var u8 = new Uint8Array([1, 2, 300]); print(u8.join(), u8.length, u8.byteLength, Uint8Array.BYTES_PER_ELEMENT, Object.prototype.toString.call(u8));
var f32 = new Float32Array(2); f32[0] = 1.1; print(f32[0], f32[0] === 1.1, Math.fround(1.1) === f32[0]);
var buf = new ArrayBuffer(8); var dv = new DataView(buf); dv.setInt16(0, -2); dv.setFloat32(4, 1.5, true); print(dv.getUint16(0), new Uint8Array(buf).join(), dv.getFloat32(4, true));
var i32 = Int32Array.from([3, 1, 2]); i32.sort(); print(i32.join(), i32.map(x => x * 2).join(), i32.subarray(1).join(), i32.slice(-1)[0], [...i32.entries()].join("|"));
var u8c = new Uint8ClampedArray([300, -5, 1.5, 2.5]); print(u8c.join()); var i8 = new Int8Array([200]); print(i8[0]);
print(new BigInt64Array([2n ** 63n])[0], new BigUint64Array([-1n])[0], new Uint16Array(new Uint8Array([1, 2]).buffer)[0]);
print(Object.getOwnPropertyNames(new Uint8Array(2)).join(), 5 in new Uint8Array(2), "1" in new Uint8Array(2), new Uint8Array(2)[5]);
var ab2 = new ArrayBuffer(4, { maxByteLength: 8 }); print(ab2.resizable, ab2.maxByteLength); ab2.resize(8); print(ab2.byteLength, ab2.slice(2).byteLength);
print(structuredCloneLike({ a: [1, { b: 2 }] })); function structuredCloneLike(v) { return JSON.stringify(JSON.parse(JSON.stringify(v))); }
async function asyncOrder() { const out = []; const p1 = new Promise(r => setTimeoutShim(() => { out.push("p1"); r(); })); out.push("sync"); await p1; out.push("after"); return out.join(); }
function setTimeoutShim(f) { Promise.resolve().then(f); }
asyncOrder().then(v => print("asyncOrder", v));
var q = []; Promise.resolve().then(() => q.push(1)); queueMicrotaskShim(() => q.push(2)); (async () => { q.push(0); await undefined; q.push(3); })(); Promise.resolve().then(() => Promise.resolve().then(() => print("queue", q.join())));
function queueMicrotaskShim(f) { Promise.resolve().then(f); }
var gen = (function* () { try { yield 1; } finally { yield "from finally"; } })(); gen.next(); print(JSON.stringify(gen.return("r")), JSON.stringify(gen.next()), JSON.stringify(gen.next()));
var ag = (async function* () { yield 1; yield Promise.resolve(2); return 3; })(); Promise.all([ag.next(), ag.next(), ag.next(), ag.next()]).then(rs => print("ag", JSON.stringify(rs)));
