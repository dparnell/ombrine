package regexp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestZZCorpusTiming replays a fuzz corpus directory and logs slow entries.
// Usage: CORPUS=$(go env GOCACHE)/fuzz/browser/js/regexp/FuzzCompileExec go test -run ZZ -v
func TestZZCorpusTiming(t *testing.T) {
	dir := os.Getenv("CORPUS")
	if dir == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(dir + "/*")
	for _, fn := range files {
		b, _ := os.ReadFile(fn)
		lines := strings.Split(string(b), "\n")
		pat, _ := strconv.Unquote(strings.TrimSuffix(strings.TrimPrefix(lines[1], "string("), ")"))
		bs := strings.TrimSuffix(strings.TrimPrefix(lines[2], "byte("), ")")
		r, _, _, _ := strconv.UnquoteChar(strings.Trim(bs, "'"), '\'')
		fl64 := uint64(r)
		in, _ := strconv.Unquote(strings.TrimSuffix(strings.TrimPrefix(lines[3], "[]byte("), ")"))
		start := time.Now()
		fl := uint8(fl64)
		flags := Flags{IgnoreCase: fl&2 != 0, Multiline: fl&4 != 0, DotAll: fl&8 != 0, Unicode: fl&16 != 0 && fl&32 == 0, UnicodeSets: fl&32 != 0, Sticky: fl&64 != 0}
		for _, p := range [][]uint16{FromString(pat), unitsFromBytes([]byte(pat))} {
			re, err := Compile(p, flags)
			if err != nil {
				continue
			}
			re.SetStepLimit(200000)
			for _, inp := range [][]uint16{FromString(in), unitsFromBytes([]byte(in))} {
				for _, s := range []int{0, 1, len(inp) / 2, len(inp)} {
					re.ExecErr(inp, s)
				}
			}
		}
		if d := time.Since(start); d > 20*time.Millisecond {
			t.Logf("%v %q flags=%d inlen=%d", d, pat, fl, len(in))
		}
	}
}
