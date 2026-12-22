package js

import (
	"os"
	"testing"
)

func benchScript(b *testing.B, src string) {
	for i := 0; i < b.N; i++ {
		rt := New()
		if _, err := rt.RunScript("bench.js", src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFib27(b *testing.B) {
	benchScript(b, `function fib(n) { return n < 2 ? n : fib(n - 1) + fib(n - 2); } fib(27)`)
}

func BenchmarkStringConcat(b *testing.B) {
	benchScript(b, `var s = ""; for (var i = 0; i < 200000; i++) s += "ab" + i; s.length`)
}

func BenchmarkArrayJoin(b *testing.B) {
	benchScript(b, `var parts = []; for (let i = 0; i < 200000; i++) parts.push("x" + i); parts.join(",").length`)
}

func BenchmarkGlobalLoop(b *testing.B) {
	benchScript(b, `var o = { x: 0 }; for (var i = 0; i < 1000000; i++) o.x += i;`)
}

func BenchmarkClassAlloc(b *testing.B) {
	benchScript(b, `class P { constructor(x) { this.x = x; } get dbl() { return this.x * 2; } } var acc = 0; for (let i = 0; i < 300000; i++) acc += new P(i).dbl;`)
}

// BenchmarkFile runs the script named by $JSBENCH (for ad-hoc profiling).
func BenchmarkFile(b *testing.B) {
	f := os.Getenv("JSBENCH")
	if f == "" {
		b.Skip("JSBENCH not set")
	}
	src, err := os.ReadFile(f)
	if err != nil {
		b.Fatal(err)
	}
	benchScript(b, string(src))
}
