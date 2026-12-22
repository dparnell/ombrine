function* counter(n) { for (let i = 0; i < n; i++) { const r = yield i; if (r) print("recv", r); } return "done"; }
var g = counter(3); print(JSON.stringify(g.next()), JSON.stringify(g.next("x")), JSON.stringify(g.next()), JSON.stringify(g.next()), JSON.stringify(g.next()));
function* fin() { try { yield 1; yield 2; } finally { print("cleanup"); } }
var f = fin(); f.next(); print(JSON.stringify(f.return(9)), JSON.stringify(f.next()));
for (const v of fin()) { print("v", v); break; }
function* thrower() { try { yield 1; } catch (e) { print("caught", e); yield 2; } }
var t = thrower(); t.next(); print(JSON.stringify(t.throw("err")), JSON.stringify(t.next()));
function* deleg() { var r = yield* counter(2); print("inner returned", r); yield* "ab"; }
print([...deleg()].join());
var it = { [Symbol.iterator]() { let i = 0; return { next: () => ({ value: i++, done: i > 3 }), return() { print("return called"); return {}; } }; } };
for (const x of it) { if (x === 1) break; print(x); }
var [p, q] = it; print(p, q);
function* inf() { let i = 0; while (true) yield i++; }
var [a1, a2, a3] = inf(); print(a1, a2, a3);
print(Array.from(counter(4)).join(), Math.max(...counter(5)));
var gen = (function* () { yield this.x; }).call({ x: "this" }); print(gen.next().value);
function* argsGen() { yield arguments.length; } print(argsGen(1, 2, 3).next().value);
var go = counter(1); print(go[Symbol.iterator]() === go, Object.prototype.toString.call(go));
try { var running = (function* () { running.next(); })(); running.next(); } catch (e) { print(e.name); }
var order = [];
async function a1f() { order.push("a1 start"); await a2f(); order.push("a1 end"); }
async function a2f() { order.push("a2"); }
a1f(); Promise.resolve().then(() => order.push("p1")).then(() => order.push("p2")); order.push("sync");
setTimeoutLike(() => print(order.join(" | ")));
function setTimeoutLike(cb) { Promise.resolve().then().then().then().then().then(cb); }
async function thrower2() { throw new Error("async fail"); } thrower2().catch(e => print("caught async", e.message));
async function tc() { try { await Promise.reject(new Error("rej")); } catch (e) { return "handled " + e.message; } } tc().then(print);
(async () => { const r = await Promise.all([1, Promise.resolve(2), new Promise(r => r(3))]); print("all", r.join()); })();
Promise.allSettled([Promise.reject(1), 2]).then(r => print("settled", r.map(x => x.status).join()));
Promise.any([Promise.reject(1), Promise.resolve(2)]).then(v => print("any", v));
Promise.any([Promise.reject(1)]).catch(e => print("anyfail", e.constructor.name, e.errors.join()));
Promise.race([new Promise(() => {}), Promise.resolve("fast")]).then(v => print("race", v));
Promise.resolve(1).finally(() => print("finally")).then(v => print("after finally", v));
var thenable = { then(res) { res("thenable!"); } }; Promise.resolve(thenable).then(print);
(async function () { for await (const x of [Promise.resolve("fa1"), "fa2"]) print(x); })();
