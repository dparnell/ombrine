package js

import (
	"os"
	"testing"
)

// BenchmarkFileRead runs $JSBENCH with a readFile() helper (profiling aid).
func BenchmarkFileRead(b *testing.B) {
	f := os.Getenv("JSBENCH")
	if f == "" {
		b.Skip("JSBENCH not set")
	}
	src, err := os.ReadFile(f)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < b.N; i++ {
		rt := New()
		rt.Global().Set(rt, "readFile", rt.NewFunction("readFile", 1, func(rt *Runtime, this Value, args []Value) (Value, error) {
			p, _ := rt.ToString(args[0])
			data, err := os.ReadFile(p)
			if err != nil {
				return Undefined, rt.NewError(GenericError, "%v", err)
			}
			return String(string(data)), nil
		}).Value())
		if _, err := rt.RunScript("bench.js", string(src)); err != nil {
			b.Fatal(err)
		}
	}
}
