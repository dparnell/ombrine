package brotli

import (
	"errors"
	"os"
	"testing"
)

// testdata/zeros40m.brbomb is 40 MiB of zeros compressed at quality 11
// (67 bytes), generated once at development time with the Python brotli
// module. The size cap must stop decoding early without allocating the
// whole output.
func TestBombCap(t *testing.T) {
	comp, err := os.ReadFile("testdata/zeros40m.brbomb")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(comp, 1<<20); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("1 MiB cap: %v", err)
	}
	out, err := Decode(comp, 40<<20)
	if err != nil || len(out) != 40<<20 {
		t.Fatalf("full decode: %d bytes, %v", len(out), err)
	}
	for i, b := range out {
		if b != 0 {
			t.Fatalf("byte %d = %d", i, b)
		}
	}
}
