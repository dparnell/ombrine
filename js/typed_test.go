package js

import (
	"strings"
	"testing"
	"time"
)

func typedRun(t *testing.T, src string) (string, error) {
	t.Helper()
	rt := New()
	v, err := rt.RunScript("typed.js", src)
	if err != nil {
		return "", err
	}
	s, err := rt.ToString(v)
	return s, err
}

func TestTypedArrays(t *testing.T) {
	tests := []struct {
		src, want string
	}{
		// construction
		{`new Uint8Array(4).length`, "4"},
		{`new Int16Array([1, 2, 3]).join()`, "1,2,3"},
		{`new Float64Array(new Set([1.5, 2.5])).join()`, "1.5,2.5"},
		{`new Uint8Array({length: 2, 0: 7, 1: 300}).join()`, "7,44"},
		{`new Int8Array(new Uint8Array([255, 128])).join()`, "-1,-128"},
		{`var b = new ArrayBuffer(8); var a = new Uint16Array(b, 2, 2); a.length + ',' + a.byteOffset + ',' + a.byteLength`, "2,2,4"},
		{`var b = new ArrayBuffer(8); new Uint32Array(b, 4).length`, "1"},
		{`try { new Uint32Array(new ArrayBuffer(8), 3) } catch (e) { e.constructor.name }`, "RangeError"},
		{`try { new Uint32Array(new ArrayBuffer(7)) } catch (e) { e.constructor.name }`, "RangeError"},
		{`try { Uint8Array(2) } catch (e) { e.constructor.name }`, "TypeError"},
		{`try { new Uint8Array(-1) } catch (e) { e.constructor.name }`, "RangeError"},
		{`Object.getPrototypeOf(Int8Array) === Object.getPrototypeOf(Uint8Array)`, "true"},
		{`Object.getPrototypeOf(Int8Array.prototype) === Object.getPrototypeOf(Float32Array.prototype)`, "true"},
		{`Int32Array.BYTES_PER_ELEMENT + ',' + new Float64Array(1).BYTES_PER_ELEMENT`, "4,8"},
		{`Object.prototype.toString.call(new Uint8ClampedArray(1))`, "[object Uint8ClampedArray]"},
		// conversions
		{`var a = new Uint8ClampedArray(4); a[0] = 300; a[1] = -5; a[2] = 1.5; a[3] = 2.5; a.join()`, "255,0,2,2"},
		{`var a = new Int32Array(1); a[0] = 2**32 + 5; a[0]`, "5"},
		{`var a = new Uint32Array(1); a[0] = -1; a[0]`, "4294967295"},
		{`var a = new Float32Array(1); a[0] = 0.1; a[0]`, "0.10000000149011612"},
		{`var a = new Float16Array(3); a[0] = 1.5; a[1] = 65504; a[2] = 70000; a.join()`, "1.5,65504,Infinity"},
		{`var a = new Float16Array(1); a[0] = 1e-7; a[0]`, "1.1920928955078125e-7"},
		{`var a = new BigInt64Array(2); a[0] = -1n; a[1] = 2n**63n; a.join()`, "-1,-9223372036854775808"},
		{`var a = new BigUint64Array(1); a[0] = -1n; a[0]`, "18446744073709551615"},
		{`try { new BigInt64Array(1)[0] = 1 } catch (e) { e.constructor.name }`, "TypeError"},
		{`try { new BigInt64Array([1n]).set(new Int8Array(1)) } catch (e) { e.constructor.name }`, "TypeError"},
		// exotic indexing
		{`var a = new Uint8Array(2); a[5] = 1; a[5] + ',' + ('5' in a) + ',' + a.hasOwnProperty(1)`, "undefined,false,true"},
		{`var a = new Uint8Array(2); a['-0'] = 1; a['1.5'] = 2; Object.keys(a).join()`, "0,1"},
		{`var a = new Uint8Array(2); a.foo = 3; Object.keys(a).join()`, "0,1,foo"},
		{`Uint8Array.prototype[3] = 9; new Uint8Array(2)[3]`, "undefined"},
		{`var a = new Uint8Array(2); delete a[0]`, "false"},
		{`var a = new Uint8Array(2); delete a[5]`, "true"},
		{`var a = new Uint8Array(2); Object.defineProperty(a, 0, {value: 7}); a[0]`, "7"},
		{`var a = new Uint8Array(2); try { Object.defineProperty(a, 0, {value: 7, configurable: false}); 'no' } catch (e) { e.constructor.name }`, "TypeError"},
		{`JSON.stringify(Object.getOwnPropertyDescriptor(new Uint8Array([4]), 0))`, `{"value":4,"writable":true,"enumerable":true,"configurable":true}`},
		// methods
		{`new Int8Array([3, 1, 2]).sort().join()`, "1,2,3"},
		{`new Float64Array([NaN, 1, -0, 0, -Infinity]).sort().join()`, "-Infinity,0,0,1,NaN"},
		{`var a = new Float64Array([0, -0]).sort(); Object.is(a[0], -0)`, "true"},
		{`new Int32Array([1, 2, 3, 4]).sort((a, b) => b - a).join()`, "4,3,2,1"},
		{`new Uint8Array([1, 2, 3]).map(x => x * 2).join()`, "2,4,6"},
		{`new Uint8Array([1, 2, 3, 4]).filter(x => x % 2).join()`, "1,3"},
		{`new Uint8Array([1, 2, 3]).reduce((a, b) => a + b)`, "6"},
		{`new Uint8Array([1, 2, 3]).reduceRight((a, b) => a + '' + b, '')`, "321"},
		{`new Uint8Array([1, 2, 3, 4, 5]).subarray(1, 3).join()`, "2,3"},
		{`var a = new Uint8Array([1, 2, 3, 4, 5]); var s = a.subarray(1); s[0] = 9; a[1]`, "9"},
		{`new Uint8Array([1, 2, 3, 4, 5]).slice(-2).join()`, "4,5"},
		{`new Uint8Array([1, 2, 3, 4, 5]).copyWithin(0, 3).join()`, "4,5,3,4,5"},
		{`new Uint8Array([1, 2, 3, 4, 5]).copyWithin(1, 0, 3).join()`, "1,1,2,3,5"},
		{`new Uint8Array(4).fill(7, 1, 3).join()`, "0,7,7,0"},
		{`new Float64Array(3).fill(1.5).join()`, "1.5,1.5,1.5"},
		{`new Uint8Array([1, 2, 3]).reverse().join()`, "3,2,1"},
		{`new Int16Array([1, 2, 3]).indexOf(2) + ',' + new Int16Array([1, 2, 3]).lastIndexOf(3) + ',' + new Int16Array([1]).indexOf('1')`, "1,2,-1"},
		{`new Float32Array([NaN]).includes(NaN) + ',' + new Float32Array([NaN]).indexOf(NaN)`, "true,-1"},
		{`new Uint8Array([5, 6]).at(-1)`, "6"},
		{`[...new Uint8Array([1, 2]).entries()].join('|')`, "0,1|1,2"},
		{`[...new Uint8Array([1, 2]).keys()].join()`, "0,1"},
		{`[...new Uint8Array([1, 2])].join()`, "1,2"},
		{`Uint8Array.prototype.values === Uint8Array.prototype[Symbol.iterator]`, "true"},
		{`Uint8Array.prototype.toString === Array.prototype.toString`, "true"},
		{`new Uint8Array([1, 2]).toString()`, "1,2"},
		{`var a = new Uint8Array(5); a.set([1, 2], 2); a.join()`, "0,0,1,2,0"},
		{`var a = new Uint8Array(4); a.set(new Float64Array([1.7, 300]), 1); a.join()`, "0,1,44,0"},
		{`var a = new Uint8Array([1,2,3,4]); a.set(a.subarray(0, 3), 1); a.join()`, "1,1,2,3"},
		{`var a = new Uint16Array([1,2,3,4]); a.set(new Uint8Array(a.buffer, 0, 4), 0); a.join()`, "1,0,2,0"},
		{`try { new Uint8Array(2).set([1, 2, 3]) } catch (e) { e.constructor.name }`, "RangeError"},
		{`new Uint8Array([3, 1, 2]).toSorted().join() + '|' + new Uint8Array([1, 2]).toReversed().join()`, "1,2,3|2,1"},
		{`new Uint8Array([1, 2, 3]).with(-1, 9).join()`, "1,2,9"},
		{`try { new Uint8Array(1).with(5, 1) } catch (e) { e.constructor.name }`, "RangeError"},
		{`new Uint8Array([1, 2, 3]).find(x => x > 1) + ',' + new Uint8Array([1, 2, 3]).findLastIndex(x => x < 3)`, "2,1"},
		{`new Uint8Array([1, 2]).every(x => x > 0) + ',' + new Uint8Array([1, 2]).some(x => x > 1)`, "true,true"},
		{`var s = 0; new Uint8Array([1, 2, 3]).forEach(x => s += x); s`, "6"},
		{`Uint8Array.from([1, 2, 3], x => x * 10).join()`, "10,20,30"},
		{`Uint8Array.from({length: 2, 0: 1, 1: 2}).join()`, "1,2"},
		{`Int8Array.of(1, -1, 300).join()`, "1,-1,44"},
		{`class M extends Uint8Array {}; var m = new M(3); (m.map(x => x) instanceof M) + ',' + (m.subarray(1) instanceof M)`, "true,true"},
		{`new Uint8Array([1, 2]).join('-')`, "1-2"},
		{`new BigInt64Array([1n, 3n, 2n]).sort().join()`, "1,2,3"},
		{`Object.getOwnPropertyNames(Object.getPrototypeOf(Int8Array.prototype)).includes('findLast')`, "true"},
		// ArrayBuffer
		{`new ArrayBuffer(10).slice(2, 5).byteLength`, "3"},
		{`var b = new ArrayBuffer(4); new Uint8Array(b)[1] = 5; new Uint8Array(b.slice(1))[0]`, "5"},
		{`ArrayBuffer.isView(new DataView(new ArrayBuffer(1))) + ',' + ArrayBuffer.isView(new Uint8Array(1)) + ',' + ArrayBuffer.isView([])`, "true,true,false"},
		{`var b = new ArrayBuffer(4, {maxByteLength: 16}); var a = new Uint8Array(b); b.resize(8); a.length + ',' + b.resizable + ',' + b.maxByteLength`, "8,true,16"},
		{`var b = new ArrayBuffer(8, {maxByteLength: 16}); var a = new Uint8Array(b, 0, 8); b.resize(4); a.length + ',' + a.byteLength`, "0,0"},
		{`var b = new ArrayBuffer(8, {maxByteLength: 16}); var a = new Uint8Array(b, 0, 8); b.resize(4); try { a.fill(1) } catch (e) { e.constructor.name }`, "TypeError"},
		{`var b = new ArrayBuffer(4, {maxByteLength: 8}); new Uint8Array(b).fill(3); b.resize(2); b.resize(4); new Uint8Array(b).join()`, "3,3,0,0"},
		{`try { new ArrayBuffer(4, {maxByteLength: 8}).resize(9) } catch (e) { e.constructor.name }`, "RangeError"},
		{`try { new ArrayBuffer(4).resize(2) } catch (e) { e.constructor.name }`, "TypeError"},
		{`var b = new ArrayBuffer(4); new Uint8Array(b)[0] = 1; var c = b.transfer(); b.detached + ',' + b.byteLength + ',' + c.byteLength + ',' + new Uint8Array(c)[0]`, "true,0,4,1"},
		{`var b = new ArrayBuffer(4); var a = new Uint8Array(b); b.transfer(); a.length + ',' + a[0]`, "0,undefined"},
		{`var b = new ArrayBuffer(4); var a = new Uint8Array(b); b.transfer(); try { a.join() } catch (e) { e.constructor.name }`, "TypeError"},
		{`var b = new ArrayBuffer(2, {maxByteLength: 8}); var c = b.transfer(6); c.resizable + ',' + c.byteLength`, "true,6"},
		{`var b = new ArrayBuffer(2, {maxByteLength: 8}); var c = b.transferToFixedLength(); c.resizable`, "false"},
		{`var b = new ArrayBuffer(2); b.transfer(); try { b.slice() } catch (e) { e.constructor.name }`, "TypeError"},
		{`Object.prototype.toString.call(new ArrayBuffer(1))`, "[object ArrayBuffer]"},
		{`var s = new SharedArrayBuffer(4, {maxByteLength: 8}); s.grow(6); s.byteLength + ',' + s.growable`, "6,true"},
		{`try { ArrayBuffer.prototype.slice.call(new SharedArrayBuffer(1)) } catch (e) { e.constructor.name }`, "TypeError"},
		{`try { new ArrayBuffer(2**40) } catch (e) { e.constructor.name }`, "RangeError"},
		// length tracking views
		{`var b = new ArrayBuffer(4, {maxByteLength: 16}); var a = new Uint16Array(b, 2); b.resize(10); a.length`, "4"},
		{`var b = new ArrayBuffer(4, {maxByteLength: 16}); var a = new Uint16Array(b, 2); b.resize(1); a.length + ',' + a.byteOffset`, "0,0"},
		// DataView
		{`var d = new DataView(new ArrayBuffer(8)); d.setInt16(0, -2); d.getInt16(0) + ',' + d.getUint16(0) + ',' + d.getUint8(0)`, "-2,65534,255"},
		{`var d = new DataView(new ArrayBuffer(8)); d.setUint32(0, 0x01020304, true); d.getUint8(0) + ',' + d.getUint32(0)`, "4,67305985"},
		{`var d = new DataView(new ArrayBuffer(8)); d.setFloat64(0, Math.PI); d.getFloat64(0)`, "3.141592653589793"},
		{`var d = new DataView(new ArrayBuffer(8)); d.setFloat32(0, 1.5, true); d.getFloat32(0, true)`, "1.5"},
		{`var d = new DataView(new ArrayBuffer(8)); d.setFloat16(0, -2.5); d.getFloat16(0)`, "-2.5"},
		{`var d = new DataView(new ArrayBuffer(8)); d.setBigInt64(0, -5n); d.getBigInt64(0) + ',' + d.getBigUint64(0)`, "-5,18446744073709551611"},
		{`var d = new DataView(new ArrayBuffer(8), 2, 4); d.byteLength + ',' + d.byteOffset`, "4,2"},
		{`try { new DataView(new ArrayBuffer(4)).getInt32(1) } catch (e) { e.constructor.name }`, "RangeError"},
		{`try { new DataView(new ArrayBuffer(4), 5) } catch (e) { e.constructor.name }`, "RangeError"},
		{`try { new DataView({}) } catch (e) { e.constructor.name }`, "TypeError"},
		{`var b = new ArrayBuffer(4); var d = new DataView(b); b.transfer(); try { d.getInt8(0) } catch (e) { e.constructor.name }`, "TypeError"},
		{`var b = new ArrayBuffer(4, {maxByteLength: 8}); var d = new DataView(b); b.resize(8); d.byteLength`, "8"},
	}
	for _, tc := range tests {
		got, err := typedRun(t, tc.src)
		if err != nil {
			t.Errorf("%s\n  error: %v", tc.src, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s\n  got  %q\n  want %q", tc.src, got, tc.want)
		}
	}
}

func TestTypedArrayLimits(t *testing.T) {
	// huge allocations must fail cleanly
	for _, src := range []string{
		`new Float64Array(2**31)`,
		`new ArrayBuffer(2**32)`,
		`new ArrayBuffer(8, {maxByteLength: 2**40}).resize(2**33)`,
	} {
		_, err := typedRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "RangeError") {
			t.Errorf("%s: want RangeError, got %v", src, err)
		}
	}
	// memory limit terminates
	rt := New()
	rt.SetMemoryLimit(64 << 20)
	_, err := rt.RunScript("mem.js", `var keep = []; for (;;) keep.push(new ArrayBuffer(16 << 20));`)
	if err == nil {
		t.Fatal("expected memory limit termination")
	}
	// interrupt in a long typed-array sort with comparator
	rt = New()
	go func() {
		time.Sleep(50 * time.Millisecond)
		rt.Interrupt("stop")
	}()
	_, err = rt.RunScript("sort.js", `var a = new Float64Array(1e6).map(Math.random); for (;;) a.sort((x, y) => x - y);`)
	if err == nil {
		t.Fatal("expected interrupt")
	}
}
