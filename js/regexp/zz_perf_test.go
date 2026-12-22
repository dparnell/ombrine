package regexp

import (
	"strings"
	"testing"
)

var benchText = FromString(strings.Repeat("The quick brown fox jumps over the lazy dog. ", 20000))

func benchExec(b *testing.B, pat, flags string) {
	re := MustCompile(pat, flags)
	b.SetBytes(int64(len(benchText) * 2))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := re.ExecErr(benchText, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLiteralMiss(b *testing.B)   { benchExec(b, `lazy cat`, "") }
func BenchmarkClassMiss(b *testing.B)     { benchExec(b, `[xyz]{3}`, "") }
func BenchmarkFoldMiss(b *testing.B)      { benchExec(b, `DOG!`, "i") }
func BenchmarkPropertyMiss(b *testing.B)  { benchExec(b, `\p{Lu}{3}`, "u") }
func BenchmarkBacktrackMiss(b *testing.B) { benchExec(b, `(\w+)\s+cat`, "") }

func BenchmarkCompileFoldedClasses(b *testing.B) {
	p := FromString(strings.Repeat(`[^\p{Lu}\p{Ll}]`, 50))
	f := Flags{IgnoreCase: true, UnicodeSets: true}
	for i := 0; i < b.N; i++ {
		if _, err := Compile(p, f); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompileEmail(b *testing.B) {
	p := FromString(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)
	for i := 0; i < b.N; i++ {
		if _, err := Compile(p, Flags{IgnoreCase: true}); err != nil {
			b.Fatal(err)
		}
	}
}
