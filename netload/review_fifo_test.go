//go:build unix

package netload

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A file: URL naming a FIFO must fail promptly instead of blocking in
// open(2) forever (no writer ever shows up).
func TestReviewFileFIFODoesNotHang(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	l := &Loader{}
	done := make(chan error, 1)
	go func() {
		_, err := l.Fetch(context.Background(), Request{URL: &url.URL{Scheme: "file", Path: fifo}})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotRegularFile) {
			t.Errorf("fifo: got %v, want ErrNotRegularFile", err)
		}
	case <-time.After(3 * time.Second):
		// Unblock the stuck open so the goroutine does not outlive the test.
		if f, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			syscall.Close(f)
		}
		t.Fatal("Fetch of a FIFO blocked")
	}
}
