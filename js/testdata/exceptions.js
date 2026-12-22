function f1() { try { throw new Error("e1"); } catch (e) { return "caught " + e.message; } finally { print("f1 finally"); } }
print(f1());
function f2() { try { return "try"; } finally { return "finally"; } } print(f2());
function f3() { for (var i = 0; i < 3; i++) { try { if (i === 1) continue; if (i === 2) break; print("body", i); } finally { print("fin", i); } } return i; } print(f3());
function f4() { try { try { throw 1; } finally { print("inner finally"); } } catch (e) { return "outer caught " + e; } } print(f4());
function f5() { var log = []; outer: for (var i = 0; i < 2; i++) { try { try { break outer; } finally { log.push("a"); } } finally { log.push("b"); } } return log.join(); } print(f5());
function f6() { try { throw "x"; } catch { return "optional binding"; } } print(f6());
function f7() { try { null.f(); } catch ({ name, message }) { return name; } } print(f7());
function f8() { var r = []; for (const x of [1, 2, 3]) { try { if (x === 2) return r.join() + "|ret"; r.push(x); } finally { r.push("f" + x); } } } print(f8());
function f9() { try { throw new TypeError("t"); } catch (e) { try { throw new RangeError("r"); } catch (e2) { return e.name + e2.name; } } } print(f9());
var nested = 0; function f10() { try { return nested++; } finally { nested += 10; } } print(f10(), nested);
function f11() { try { throw 1; } catch (e) { throw 2; } finally { print("f11 finally"); } } try { f11(); } catch (e) { print("got", e); }
function f12() { L: try { break L; } finally { print("f12 fin"); } return "after"; } print(f12());
function f13() { do { try { continue; } finally { print("f13 fin"); } } while (false); return "f13 done"; } print(f13());
function deep(n) { return n === 0 ? 0 : 1 + deep(n - 1); } print(deep(1000));
function inf() { return inf(); } try { inf(); } catch (e) { print(e instanceof RangeError, e.name); }
var errs = [new Error("a"), new TypeError("b"), new RangeError("c"), new SyntaxError("d"), new ReferenceError("e"), new EvalError("f"), new URIError("g")];
print(errs.map(e => e.name + ":" + e.message + ":" + (e instanceof Error)).join(" "));
print(new Error("x", { cause: "why" }).cause, "cause" in new Error("y"), String(new Error()), Error("no new").message, Error.prototype.name, TypeError.prototype instanceof Error);
var agg = new AggregateError([1, 2], "multi"); print(agg.name, agg.message, agg.errors.length);
try { undefinedFunction(); } catch (e) { print(e.name, e.message); }
try { (void 0)(); } catch (e) { print(e.name); }
try { var obj = {}; obj.method(); } catch (e) { print(e.message); }
try { new (function () { }.prototype.constructor)(); print("ok ctor"); } catch (e) { print(e.name); }
try { new Math.max(); } catch (e) { print(e.name); }
try { Symbol() + ""; } catch (e) { print(e.name); }
try { JSON.parse("{bad"); } catch (e) { print(e.name); }
try { throw { custom: 1 }; } catch (e) { print(e.custom); }
try { eval("let let = 1"); } catch (e) { print(e.name); }
try { eval("("); } catch (e) { print(e.name); }
try { [].length = 2 ** 32; } catch (e) { print(e.name); }
try { "abc".repeat(-1); } catch (e) { print(e.name); }
try { null[Symbol.iterator]; } catch (e) { print(e.name); }
try { for (const x of 5) { } } catch (e) { print(e.name); }
try { let x = x + 1; } catch (e) { print(e.name); }
try { BigInt(1.5); } catch (e) { print(e.name); }
var e = new Error("msg"); e.name = "Custom"; print(String(e), Object.prototype.toString.call(e), e.toString === Error.prototype.toString);
print(typeof new Error().stack, Object.keys(new Error("k")).length, JSON.stringify(new Error("j")));
var p = Promise.reject(new Error("unhandled-but-caught")); p.catch(e => print("late catch", e.message));
