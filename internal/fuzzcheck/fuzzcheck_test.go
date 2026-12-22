package fuzzcheck

import (
	"strings"
	"testing"
	"time"
)

func TestMarshal(t *testing.T) {
	got := string(Marshal("a\x00", []byte{1}, true, 3, 1.5))
	want := "go test fuzz v1\nstring(\"a\\x00\")\n[]byte(\"\\x01\")\nbool(true)\nint(3)\nfloat64(1.5)\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

type fakeTB struct {
	testing.TB
	logs []string
}

func (f *fakeTB) Helper()                        {}
func (f *fakeTB) Name() string                   { return "Fake" }
func (f *fakeTB) Logf(format string, a ...any)   { f.logs = append(f.logs, format) }
func (f *fakeTB) Errorf(format string, a ...any) { f.logs = append(f.logs, format) }

func TestSoftLimits(t *testing.T) {
	ft := &fakeTB{}
	RunLimits(ft, Limits{Slow: time.Millisecond}, func() { time.Sleep(5 * time.Millisecond) }, "x")
	var sink []byte
	RunLimits(ft, Limits{Alloc: 1 << 20}, func() { sink = make([]byte, 4<<20) }, "y")
	_ = sink
	RunLimits(ft, Limits{}, func() {}, "z")
	if len(ft.logs) != 2 || !strings.Contains(ft.logs[0], "fuzzcheck") {
		t.Fatalf("logs: %q", ft.logs)
	}
}
