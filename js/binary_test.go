package js

import (
	"testing"
)

func TestBinaryAPI(t *testing.T) {
	rt := New()
	buf := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}
	u := rt.NewUint8ClampedArray(buf)
	ab := rt.NewArrayBuffer([]byte{10, 20, 30, 40})
	f := rt.NewTypedArray(TypedUint16, []byte{1, 0, 2, 0, 3})
	g := rt.Global()
	g.DefineDataProperty("u", u.Value(), true, true, true)
	g.DefineDataProperty("ab", ab.Value(), true, true, true)
	g.DefineDataProperty("f", f.Value(), true, true, true)
	v, err := rt.RunScript("b.js", `u[0] = 300; u[1] = -5;
		var dv = new DataView(ab, 1, 2); dv.setUint8(0, 99);
		[Object.prototype.toString.call(u), u.length, u[8], new Uint8Array(ab).join(), f.length, f[2], f.buffer.byteLength].join()`)
	if err != nil {
		t.Fatal(err)
	}
	if v.StringValue() != "[object Uint8ClampedArray],9,9,10,99,30,40,2,,5" {
		t.Fatalf("got %q", v.StringValue())
	}
	if buf[0] != 255 || buf[1] != 0 {
		t.Fatalf("not aliased: %v", buf[:2])
	}
	b, kind, ok := u.TypedArrayBytes()
	if !ok || kind != TypedUint8Clamped || &b[0] != &buf[0] || len(b) != 9 {
		t.Fatalf("TypedArrayBytes: %v %v %v", b, kind, ok)
	}
	sub, _ := rt.RunScript("s.js", `u.subarray(2, 5)`)
	sb, _, ok := sub.Object().TypedArrayBytes()
	if !ok || len(sb) != 3 || &sb[0] != &buf[2] {
		t.Fatalf("subarray bytes %v", sb)
	}
	dv, _ := rt.RunScript("d.js", `dv`)
	db, ok := dv.Object().BufferSourceBytes()
	if !ok || len(db) != 2 || db[0] != 99 {
		t.Fatalf("DataView bytes %v", db)
	}
	ab2, ok := ab.ArrayBufferBytes()
	if !ok || len(ab2) != 4 || ab2[1] != 99 {
		t.Fatalf("ArrayBufferBytes %v", ab2)
	}
	old, ok := ab.DetachArrayBuffer()
	if !ok || len(old) != 4 {
		t.Fatal("detach")
	}
	if _, ok := ab.ArrayBufferBytes(); ok {
		t.Fatal("detached buffer still has bytes")
	}
	v, _ = rt.RunScript("d2.js", `[ab.detached, ab.byteLength, dv.buffer === ab].join()`)
	if v.StringValue() != "true,0,true" {
		t.Fatalf("after detach: %s", v.StringValue())
	}
	if _, ok := rt.NewObject().ArrayBufferBytes(); ok {
		t.Fatal("plain object")
	}
}

func TestBinaryAPIMemoryCharged(t *testing.T) {
	rt := New()
	rt.SetMemoryLimit(64 << 20)
	g := rt.Global()
	g.DefineDataProperty("make", rt.NewFunction("make", 0, func(rt *Runtime, this Value, args []Value) (Value, error) {
		return rt.NewUint8Array(make([]byte, 1<<20)).Value(), nil
	}).Value(), true, true, true)
	_, err := rt.RunScript("m.js", `var a = []; for (;;) a.push(make())`)
	if !isInterrupted(err) {
		t.Fatalf("want termination, got %v", err)
	}
}

// BenchmarkBinaryRoundTrip4MB moves 4 MB from Go to a Uint8ClampedArray and
// back (as canvas getImageData/putImageData do): one copy each way.
func BenchmarkBinaryRoundTrip4MB(b *testing.B) {
	rt := New()
	src := make([]byte, 4<<20)
	dst := make([]byte, 4<<20)
	for i := range src {
		src[i] = byte(i)
	}
	b.SetBytes(int64(len(src)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf := make([]byte, len(src))
		copy(buf, src)
		ta := rt.NewUint8ClampedArray(buf)
		bs, _, _ := ta.TypedArrayBytes()
		copy(dst, bs)
	}
	if dst[12345] != src[12345] {
		b.Fatal("mismatch")
	}
}
