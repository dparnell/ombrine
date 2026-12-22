package js

import (
	"os"
	"testing"
)

// TestDisasm prints the bytecode of $JSDISASM (debugging aid).
func TestDisasm(t *testing.T) {
	src := os.Getenv("JSDISASM")
	if src == "" {
		t.Skip("JSDISASM not set")
	}
	rt := New()
	code, err := rt.compileScript("d.js", src)
	if err != nil {
		t.Fatal(err)
	}
	var dump func(fc *FuncCode)
	dump = func(fc *FuncCode) {
		t.Logf("== %s\n%s", fc.name, fc.disassemble())
		for _, c := range fc.funcs {
			dump(c)
		}
	}
	dump(code)
}
