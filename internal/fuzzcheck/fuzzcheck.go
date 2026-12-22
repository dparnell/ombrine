// Package fuzzcheck runs one fuzz iteration under a watchdog so fuzz targets
// catch resource blowups as well as panics.
//
// Soft limits (wall time, bytes allocated during the iteration) are logged.
// When $FUZZ_FINDINGS names a directory, the input is also written there in
// the Go fuzz corpus format (ready to drop into testdata/fuzz/FuzzX/). With
// FUZZ_STRICT=1 they fail the test, which is how findings are reproduced
// locally. Hard limits (a hang or a runaway live heap) dump all goroutine
// stacks and crash the process, so the fuzzing engine records the input as a
// crasher.
//
// Environment overrides: FUZZ_SLOW and FUZZ_HANG (durations, e.g. "1s"),
// FUZZ_ALLOC and FUZZ_HEAP (MiB).
package fuzzcheck

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Limits bounds one iteration. Zero fields take the defaults.
type Limits struct {
	Slow  time.Duration // soft: wall time (default 1s)
	Alloc uint64        // soft: bytes allocated during the iteration (default 256 MiB)
	Hang  time.Duration // hard: wall time after which the process crashes (default 20s)
	Heap  uint64        // hard: live heap objects (default 2 GiB)
}

func envDur(name string, def time.Duration) time.Duration {
	if s := os.Getenv(name); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			return d
		}
	}
	return def
}

func envMiB(name string, def uint64) uint64 {
	if s := os.Getenv(name); s != "" {
		if n, err := strconv.ParseUint(s, 10, 64); err == nil && n > 0 {
			return n << 20
		}
	}
	return def
}

func (l Limits) withDefaults() Limits {
	if l.Slow <= 0 {
		l.Slow = envDur("FUZZ_SLOW", time.Second)
	}
	if l.Alloc == 0 {
		l.Alloc = envMiB("FUZZ_ALLOC", 256<<20)
	}
	if l.Hang <= 0 {
		l.Hang = envDur("FUZZ_HANG", 20*time.Second)
	}
	if l.Heap == 0 {
		l.Heap = envMiB("FUZZ_HEAP", 2<<30)
	}
	return l
}

var (
	findingsDir = os.Getenv("FUZZ_FINDINGS")
	strict      = os.Getenv("FUZZ_STRICT") == "1"
	written     atomic.Int32
)

const maxFindingsPerProcess = 100

// Run calls fn under the default limits. args are the fuzz arguments, in
// order; they are only used to record the input of a finding.
func Run(t testing.TB, fn func(), args ...any) { RunLimits(t, Limits{}, fn, args...) }

// RunLimits is Run with explicit limits.
func RunLimits(t testing.TB, l Limits, fn func(), args ...any) {
	t.Helper()
	l = l.withDefaults()
	name := t.Name()
	done := make(chan struct{})
	go watchdog(name, l, done, args)
	before := allocBytes()
	start := time.Now()
	func() {
		defer close(done)
		fn()
	}()
	el := time.Since(start)
	alloc := allocBytes() - before
	var why []string
	if el > l.Slow {
		why = append(why, fmt.Sprintf("slow: %v > %v", el.Round(time.Millisecond), l.Slow))
	}
	if alloc > l.Alloc {
		why = append(why, fmt.Sprintf("alloc: %d MiB > %d MiB", alloc>>20, l.Alloc>>20))
	}
	if len(why) == 0 {
		return
	}
	msg := strings.Join(why, "; ")
	kind := "slow"
	if el <= l.Slow {
		kind = "alloc"
	}
	file := record(name, kind, msg, args)
	if strict {
		t.Errorf("fuzzcheck: %s (input: %s)", msg, file)
	} else {
		t.Logf("fuzzcheck: %s (input: %s)", msg, file)
	}
}

func watchdog(name string, l Limits, done <-chan struct{}, args []any) {
	hang := time.NewTimer(l.Hang)
	defer hang.Stop()
	// Poll the live heap only once the iteration is not trivially short.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-hang.C:
			msg := fmt.Sprintf("hang: iteration still running after %v", l.Hang)
			file := record(name, "hang", msg, args)
			debug.SetTraceback("all")
			panic(fmt.Sprintf("fuzzcheck %s: %s (input: %s)", name, msg, file))
		case <-tick.C:
			if h := heapBytes(); h > l.Heap {
				msg := fmt.Sprintf("heap: live heap %d MiB > %d MiB", h>>20, l.Heap>>20)
				file := record(name, "heap", msg, args)
				debug.SetTraceback("all")
				panic(fmt.Sprintf("fuzzcheck %s: %s (input: %s)", name, msg, file))
			}
		}
	}
}

var (
	allocSample = []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	heapSample  = []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
)

// allocBytes is only called from the iteration's goroutine; heapBytes only
// from watchdogs, which may overlap, so it uses its own sample slice.
func allocBytes() uint64 {
	metrics.Read(allocSample)
	if allocSample[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return allocSample[0].Value.Uint64()
}

func heapBytes() uint64 {
	s := []metrics.Sample{{Name: heapSample[0].Name}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64()
}

// record writes the input to $FUZZ_FINDINGS and returns the file name ("" if
// not written).
func record(name, kind, msg string, args []any) string {
	if findingsDir == "" || written.Add(1) > maxFindingsPerProcess {
		return ""
	}
	data := Marshal(args...)
	sum := sha256.Sum256(data)
	base := fmt.Sprintf("%s-%s-%s", strings.ReplaceAll(name, "/", "_"), kind, hex.EncodeToString(sum[:8]))
	dir := findingsDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	file := filepath.Join(dir, base)
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return ""
	}
	_ = os.WriteFile(file+".txt", []byte(msg+"\n"), 0o644)
	return file
}

// Marshal encodes values in the Go fuzz corpus file format.
func Marshal(args ...any) []byte {
	var b strings.Builder
	b.WriteString("go test fuzz v1\n")
	for _, a := range args {
		switch v := a.(type) {
		case string:
			fmt.Fprintf(&b, "string(%q)\n", v)
		case []byte:
			fmt.Fprintf(&b, "[]byte(%q)\n", v)
		case bool:
			fmt.Fprintf(&b, "bool(%v)\n", v)
		case byte:
			fmt.Fprintf(&b, "byte(%q)\n", v)
		case rune:
			fmt.Fprintf(&b, "rune(%q)\n", v)
		case int:
			fmt.Fprintf(&b, "int(%d)\n", v)
		case int8:
			fmt.Fprintf(&b, "int8(%d)\n", v)
		case int16:
			fmt.Fprintf(&b, "int16(%d)\n", v)
		case int64:
			fmt.Fprintf(&b, "int64(%d)\n", v)
		case uint:
			fmt.Fprintf(&b, "uint(%d)\n", v)
		case uint16:
			fmt.Fprintf(&b, "uint16(%d)\n", v)
		case uint32:
			fmt.Fprintf(&b, "uint32(%d)\n", v)
		case uint64:
			fmt.Fprintf(&b, "uint64(%d)\n", v)
		case float32:
			fmt.Fprintf(&b, "float32(%s)\n", fmtFloat(float64(v), 32))
		case float64:
			fmt.Fprintf(&b, "float64(%s)\n", fmtFloat(v, 64))
		default:
			fmt.Fprintf(&b, "// unsupported %T: %v\n", a, a)
		}
	}
	return []byte(b.String())
}

func fmtFloat(f float64, bits int) string {
	switch {
	case math.IsNaN(f):
		return "math.NaN()"
	case math.IsInf(f, 1):
		return "math.Inf(1)"
	case math.IsInf(f, -1):
		return "math.Inf(-1)"
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
}
