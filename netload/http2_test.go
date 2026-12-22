package netload

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The default transport negotiates HTTP/2 over TLS (ALPN) even though it
// has a custom dialer and TLS config, and falls back to HTTP/1.1 when the
// server doesn't offer h2.
func TestHTTP2Negotiation(t *testing.T) {
	for _, h2 := range []bool{true, false} {
		var proto atomic.Value
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			proto.Store(r.Proto)
			w.Header().Set("Alt-Svc", `h3=":443"; ma=86400`) // ignored: no QUIC
			w.Write([]byte("ok"))
		})
		l, _, _ := dualLoader(t, h, h2, "h2.test")
		want := "HTTP/1.1"
		if h2 {
			want = "HTTP/2.0"
		}
		for i := 0; i < 2; i++ {
			resp, err := l.Fetch(context.Background(), Request{URL: mustURL(t, "https://h2.test/"), Cache: CacheNoStore})
			if err != nil {
				t.Fatalf("h2=%v: %v", h2, err)
			}
			if resp.Proto != want || proto.Load() != want || string(resp.Body) != "ok" {
				t.Errorf("h2=%v: client proto %q, server proto %v, want %s", h2, resp.Proto, proto.Load(), want)
			}
		}
	}
}

// Size caps and timeouts apply per HTTP/2 stream: one bad stream fails
// alone while others on the same connection succeed. The response header
// cap holds too, but an oversized header block is a connection error in
// HTTP/2 (HPACK state can't be resynchronized), so it only ever affects
// that server's own connection.
func TestHTTP2PerStreamLimits(t *testing.T) {
	release := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			w.Write(bytes.Repeat([]byte("x"), 3<<20))
		case "/bighdr":
			w.Header().Set("X-Big", strings.Repeat("h", 300<<10))
			w.Write([]byte("hdr"))
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-release:
			}
		case "/slowbody":
			w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-release:
			}
		default:
			w.Write([]byte("fast"))
		}
	})
	l, _, _ := dualLoader(t, h, true, "h2.test")
	defer close(release)
	var conns atomic.Int32
	tr := l.Client.Transport.(*http.Transport)
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conns.Add(1)
		return dial(ctx, network, addr)
	}
	l.Timeout = 700 * time.Millisecond
	ctx := context.Background()
	get := func(path string, limit int64) (*Response, error) {
		return l.Fetch(ctx, Request{URL: mustURL(t, "https://h2.test"+path), MaxBodySize: limit, Cache: CacheNoStore})
	}
	if resp, err := get("/warm", 0); err != nil || resp.Proto != "HTTP/2.0" {
		t.Fatalf("warm-up: %v %+v", err, resp)
	}
	var wg sync.WaitGroup
	errs := make(map[string]error)
	var mu sync.Mutex
	for _, p := range []string{"/slow", "/slowbody", "/big"} {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			_, err := get(p, 1<<20)
			mu.Lock()
			errs[p] = err
			mu.Unlock()
		}(p)
	}
	// Meanwhile, other streams on the same connection complete.
	for i := 0; i < 5; i++ {
		if resp, err := get("/fast", 0); err != nil || string(resp.Body) != "fast" {
			t.Errorf("fast stream %d: %v", i, err)
		}
	}
	wg.Wait()
	if err := errs["/big"]; !errors.Is(err, ErrTooLarge) {
		t.Errorf("/big over h2: %v, want ErrTooLarge", err)
	}
	for _, p := range []string{"/slow", "/slowbody"} {
		if err := errs[p]; err == nil || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s over h2: %v, want deadline exceeded", p, err)
		}
	}
	// The connection survived the failed streams.
	if resp, err := get("/after", 0); err != nil || string(resp.Body) != "fast" {
		t.Errorf("after failures: %v", err)
	}
	if n := conns.Load(); n != 1 {
		t.Errorf("%d TLS connections used, want 1 (streams not multiplexed?)", n)
	}
	if _, err := get("/bighdr", 0); err == nil {
		t.Error("300 KiB response header accepted over h2")
	}
	if resp, err := get("/after", 0); err != nil || string(resp.Body) != "fast" {
		t.Errorf("after header overflow: %v", err)
	}
}
