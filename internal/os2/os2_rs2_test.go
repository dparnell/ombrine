package os2

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAlone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	f, err := OpenAlone(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenAlone(p); !errors.Is(err, ErrShared) {
		t.Errorf("open twice: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	f, err = OpenAlone(p)
	if err != nil {
		t.Fatalf("after closing it: %v", err)
	}
	f.Close()
}

func TestMove(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a"), filepath.Join(d, "b")
	os.WriteFile(a, []byte("a"), 0o600)
	if err := Move(a, b); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("new"), 0o600)
	if err := Move(a, b); !errors.Is(err, os.ErrExist) {
		t.Errorf("onto a file: %v", err)
	}
	if s, _ := os.ReadFile(b); string(s) != "a" {
		t.Errorf("the file is now %q", s)
	}
}

func TestSystem(t *testing.T) {
	total, free, ok := DiskSpace(t.TempDir())
	if !ok || total <= 0 || free <= 0 || free > total {
		t.Errorf("DiskSpace = %d, %d, %v", total, free, ok)
	}
	if n := Memory(); n < 64<<20 {
		t.Errorf("Memory = %d", n)
	}
}
