package webapi

import (
	"browser/js"
)

// helperSrc defines small JS functions used by the Go bindings. They
// capture the intrinsics at window creation so later page modifications of
// builtins don't affect the bindings.
const helperSrc = `(function(){
"use strict";
const AF = Array.from, OTS = Object.prototype.toString, isView = ArrayBuffer.isView;
const fcc = String.fromCharCode, apply = Function.prototype.apply;
const U8 = Uint8Array, U8C = Uint8ClampedArray, AB = ArrayBuffer;
const ESt = Error.prototype.toString;
const taSub = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(U8.prototype), "subarray").value;
const taSet = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(U8.prototype), "set").value;
const abSlice = AB.prototype.slice;
const abLen = Object.getOwnPropertyDescriptor(AB.prototype, "byteLength").get;
function view(v) {
  // Uint8Array view over an ArrayBuffer / ArrayBufferView, or null.
  if (v instanceof AB) return new U8(v);
  if (isView(v)) return new U8(v.buffer, v.byteOffset, v.byteLength);
  return null;
}
return {
  arrayFrom: (x) => AF(x),
  tag: (v) => OTS.call(v),
  isView: (v) => isView(v),
  isArrayBuffer: (v) => v instanceof AB,
  errToString: (e) => {
    if (e instanceof Error) return apply.call(ESt, e, []);
    try { return String(e); } catch (_) { return OTS.call(e); }
  },
  newU8: (n) => new U8(n),
  newU8C: (n) => new U8C(n),
  u8set: (u, a, off) => { apply.call(taSet, u, [a, off]); },
  bufferOf: (u) => u.buffer,
  view: view,
  byteLength: (v) => { const u = view(v); return u ? u.length : -1; },
  readChunk: (u, off, len) => apply.call(fcc, null, apply.call(taSub, u, [off, off + len])),
  copyBuffer: (v) => { const u = view(v); if (!u) return null; const c = new U8(u.length); apply.call(taSet, c, [u, 0]); return c.buffer; },
  makePromiseResolved: (v) => Promise.resolve(v),
  makePromiseRejected: (v) => Promise.reject(v),
  isPromise: (v) => v instanceof Promise,
  bind: (f, t) => f.bind(t),
  defineGetterValue: (o, k, v) => Object.defineProperty(o, k, {value: v, writable: true, configurable: true, enumerable: true}),
  freeze: (o) => Object.freeze(o),
  setTag: (o, t) => Object.defineProperty(o, Symbol.toStringTag, {value: t, configurable: true}),
  ownKeys: (o) => Reflect.ownKeys(o),
  compileHandler: (src) => (0, eval)(src),
  makeIterator: (arr, kind) => {
    // kind: 0 keys, 1 values, 2 entries over a snapshot array of [k, v]
    let i = 0;
    const it = { next() { if (i >= arr.length) return {value: undefined, done: true};
      const e = arr[i++]; return {value: kind === 0 ? e[0] : kind === 1 ? e[1] : [e[0], e[1]], done: false}; },
      [Symbol.iterator]() { return this; } };
    return it;
  },
};
})()`

func (w *Window) initHelpers() {
	v, err := w.rt.RunScript("webapi:helpers", helperSrc)
	if err != nil {
		panic("webapi: helper script failed: " + err.Error())
	}
	w.helpers = v.Object()
}

// helper returns a helper function by name.
func (w *Window) helper(name string) js.Value {
	v, err := w.helpers.Get(w.rt, name)
	if err != nil || !v.IsCallable() {
		panic("webapi: unknown helper " + name)
	}
	return v
}

// callHelper calls a helper and returns its result (errors returned).
func (w *Window) callHelper(name string, args ...js.Value) (js.Value, error) {
	return w.rt.Call(w.helper(name), js.Undefined, args...)
}

// ---------------------------------------------------------------------------
// Byte transfer between Go and JS typed arrays.

const byteChunk = 32768

// NewUint8Array creates a JS Uint8Array holding a copy of b.
func (w *Window) NewUint8Array(b []byte) (js.Value, error) {
	return w.newTyped("newU8", b)
}

// NewUint8ClampedArray creates a JS Uint8ClampedArray holding a copy of b.
func (w *Window) NewUint8ClampedArray(b []byte) (js.Value, error) {
	return w.newTyped("newU8C", b)
}

// NewArrayBuffer creates a JS ArrayBuffer holding a copy of b.
func (w *Window) NewArrayBuffer(b []byte) (js.Value, error) {
	u, err := w.newTyped("newU8", b)
	if err != nil {
		return js.Undefined, err
	}
	return w.callHelper("bufferOf", u)
}

func (w *Window) newTyped(ctor string, b []byte) (js.Value, error) {
	u, err := w.callHelper(ctor, js.Number(float64(len(b))))
	if err != nil {
		return js.Undefined, err
	}
	if len(b) == 0 {
		return u, nil
	}
	set := w.helper("u8set")
	n := min(len(b), byteChunk)
	vals := make([]js.Value, n)
	for off := 0; off < len(b); off += byteChunk {
		end := min(off+byteChunk, len(b))
		chunk := vals[:end-off]
		for i, c := range b[off:end] {
			chunk[i] = js.Number(float64(c))
		}
		arr := w.rt.NewArray(chunk...)
		if _, err := w.rt.Call(set, js.Undefined, u, arr.Value(), js.Number(float64(off))); err != nil {
			return js.Undefined, err
		}
	}
	return u, nil
}

// BytesOf copies the bytes of an ArrayBuffer or ArrayBufferView. ok is
// false if v is neither.
func (w *Window) BytesOf(v js.Value) ([]byte, bool, error) {
	if !v.IsObject() {
		return nil, false, nil
	}
	u, err := w.callHelper("view", v)
	if err != nil {
		return nil, false, err
	}
	if !u.IsObject() {
		return nil, false, nil
	}
	ln, err := u.Object().Get(w.rt, "length")
	if err != nil {
		return nil, true, err
	}
	n := int(ln.Float())
	out := make([]byte, 0, n)
	rd := w.helper("readChunk")
	for off := 0; off < n; off += byteChunk {
		l := min(byteChunk, n-off)
		s, err := w.rt.Call(rd, js.Undefined, u, js.Number(float64(off)), js.Number(float64(l)))
		if err != nil {
			return nil, true, err
		}
		for _, c := range s.UTF16() {
			out = append(out, byte(c))
		}
	}
	return out, true, nil
}

// IsBufferSource reports whether v is an ArrayBuffer or ArrayBufferView.
func (w *Window) IsBufferSource(v js.Value) bool {
	if !v.IsObject() {
		return false
	}
	r, err := w.callHelper("byteLength", v)
	return err == nil && r.IsNumber() && r.Float() >= 0
}

// ---------------------------------------------------------------------------
// Promises

// NewPromise returns a promise with Go resolve/reject functions.
func (w *Window) NewPromise() (*js.Object, func(js.Value), func(js.Value)) {
	return w.rt.NewPromise()
}

// ResolvedPromise returns Promise.resolve(v).
func (w *Window) ResolvedPromise(v js.Value) js.Value {
	p, resolve, _ := w.rt.NewPromise()
	resolve(v)
	return p.Value()
}

// RejectedPromise returns a promise rejected with the JS form of err.
func (w *Window) RejectedPromise(err error) js.Value {
	p, _, reject := w.rt.NewPromise()
	reject(w.ErrorValue(err))
	return p.Value()
}

// ErrorValue converts a Go error to the JS value it would throw.
func (w *Window) ErrorValue(err error) js.Value {
	e := w.toJSError(err)
	if ex, ok := e.(*js.Exception); ok {
		return ex.Value
	}
	return js.String(e.Error())
}

// PlainObject creates an ordinary object with the given properties.
func (w *Window) PlainObject(kv ...any) *js.Object {
	o := w.rt.NewObject()
	for i := 0; i+1 < len(kv); i += 2 {
		k, _ := kv[i].(string)
		o.DefineDataProperty(k, w.ToJS(kv[i+1]), true, true, true)
	}
	return o
}

// ToJS converts simple Go values to JS.
func (w *Window) ToJS(v any) js.Value {
	switch x := v.(type) {
	case nil:
		return js.Null
	case js.Value:
		return x
	case *js.Object:
		return x.Value()
	case string:
		return js.String(x)
	case bool:
		return js.Bool(x)
	case int:
		return js.Number(float64(x))
	case int64:
		return js.Number(float64(x))
	case float64:
		return js.Number(x)
	case float32:
		return js.Number(float64(x))
	case []string:
		return w.StrArray(x)
	}
	return js.Undefined
}

// Get reads o[key] ignoring errors (undefined on error).
func (w *Window) get(o *js.Object, key string) js.Value {
	if o == nil {
		return js.Undefined
	}
	v, err := o.Get(w.rt, key)
	if err != nil {
		panic(throwSignal{err})
	}
	return v
}

// setToStringTag defines o[Symbol.toStringTag] = tag (non-writable,
// non-enumerable).
func (w *Window) setToStringTag(o *js.Object, tag string) {
	w.callHelper("setTag", o.Value(), js.String(tag))
}
