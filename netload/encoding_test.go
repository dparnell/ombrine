package netload

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"browser/internal/fuzzcheck"
	"browser/internal/zstd"
)

// testdata/*.br and *.zst were produced once at development time (Python
// brotli module at quality 11, zstd CLI v1.5.7); tests never run tools.

func readTestdata(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBrotliZstdContentEncoding(t *testing.T) {
	raw := readTestdata(t, "html.raw")
	br, zs, brzs := readTestdata(t, "html.br"), readTestdata(t, "html.zst"), readTestdata(t, "html.br.zst")
	l := reviewLoader(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ae := r.Header.Get("Accept-Encoding"); ae != "gzip, deflate, br, zstd" {
			http.Error(w, "bad Accept-Encoding "+ae, 400)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/br":
			w.Header().Set("Content-Encoding", "br")
			w.Write(br)
		case "/zstd":
			w.Header().Set("Content-Encoding", "zstd")
			w.Write(zs)
		case "/br-zstd":
			w.Header().Set("Content-Encoding", "br, zstd")
			w.Write(brzs)
		case "/zstd-gzip":
			w.Header().Set("Content-Encoding", "zstd, gzip")
			w.Write(gz(zs))
		case "/upper":
			w.Header().Set("Content-Encoding", "ZSTD")
			w.Write(zs)
		case "/bad-zstd":
			w.Header().Set("Content-Encoding", "zstd")
			w.Write(append(append([]byte(nil), zs[:len(zs)-1]...), zs[len(zs)-1]^0xff))
		}
	}))
	for _, p := range []string{"/br", "/zstd", "/br-zstd", "/zstd-gzip", "/upper"} {
		resp, err := l.Fetch(context.Background(), Request{URL: reviewURL(t, "http://enc.test"+p)})
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if !bytes.Equal(resp.Body, raw) || resp.Status != 200 {
			t.Errorf("%s: status %d, %d bytes", p, resp.Status, len(resp.Body))
		}
		if resp.Header.Get("Content-Encoding") != "" || resp.Header.Get("Content-Length") != "" {
			t.Errorf("%s: coding headers kept", p)
		}
	}
	if _, err := l.Fetch(context.Background(), Request{URL: reviewURL(t, "http://enc.test/bad-zstd")}); !errors.Is(err, zstd.ErrChecksum) {
		t.Errorf("corrupt zstd: %v", err)
	}
	// The decoded size cap applies to br and zstd too.
	for _, p := range []string{"/br", "/zstd"} {
		if _, err := l.Fetch(context.Background(), Request{URL: reviewURL(t, "http://enc.test"+p), MaxBodySize: 1000}); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s with 1000-byte cap: %v", p, err)
		}
	}
}

// br and zstd get the same decompression-bomb protection as gzip: output
// cap, ratio check, at most two layers, and the 8 MiB zstd window cap.
func TestBrotliZstdBombs(t *testing.T) {
	brBomb, zsBomb := readTestdata(t, "zeros40m.br"), readTestdata(t, "zeros40m.zst")
	bigWindow := readTestdata(t, "bigwindow.zst")
	l := reviewLoader(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/br":
			w.Header().Set("Content-Encoding", "br")
			w.Write(brBomb)
		case "/zstd":
			w.Header().Set("Content-Encoding", "zstd")
			w.Write(zsBomb)
		case "/zstd-gzip":
			w.Header().Set("Content-Encoding", "zstd, gzip")
			w.Write(gz(zsBomb))
		case "/three":
			w.Header().Set("Content-Encoding", "br, zstd, gzip")
			w.Write(gz(zsBomb))
		case "/window":
			w.Header().Set("Content-Encoding", "zstd")
			w.Write(bigWindow)
		}
	}))
	for _, tc := range []struct {
		path  string
		limit int64
		want  error
	}{
		{"/br", 0, ErrDecompressionBomb},
		{"/zstd", 0, ErrDecompressionBomb},
		{"/zstd-gzip", 0, ErrDecompressionBomb},
		{"/three", 0, ErrTooManyEncodings},
		{"/br", 1 << 20, ErrTooLarge},
		{"/zstd", 1 << 20, ErrTooLarge},
		{"/window", 0, zstd.ErrWindowTooLarge},
	} {
		resp, err := l.Fetch(context.Background(), Request{URL: reviewURL(t, "http://bomb.test"+tc.path), MaxBodySize: tc.limit})
		if !errors.Is(err, tc.want) {
			n := -1
			if resp != nil {
				n = len(resp.Body)
			}
			t.Errorf("%s (limit %d): err %v (body %d bytes), want %v", tc.path, tc.limit, err, n, tc.want)
		}
	}
}

func TestDecodeWholeCaps(t *testing.T) {
	var gotCap int
	dec := func(src []byte, max int) ([]byte, error) { gotCap = max; return nil, zstd.ErrTooLarge }
	// Ratio binds: 1 KiB input -> max(10 MiB, 100 KiB) = 10 MiB < 50 MiB.
	if _, err := decodeWhole(make([]byte, 1024), 50<<20, zstd.ErrTooLarge, dec); !errors.Is(err, ErrDecompressionBomb) || gotCap != bombMinBytes {
		t.Errorf("ratio cap: %v cap %d", err, gotCap)
	}
	// Limit binds.
	if _, err := decodeWhole(make([]byte, 1024), 1<<20, zstd.ErrTooLarge, dec); !errors.Is(err, ErrTooLarge) || gotCap != 1<<20 {
		t.Errorf("limit cap: %v cap %d", err, gotCap)
	}
	// Large input: ratio cap is 100x the input.
	if _, err := decodeWhole(make([]byte, 200<<10), 50<<20, zstd.ErrTooLarge, dec); !errors.Is(err, ErrDecompressionBomb) || gotCap != 100*(200<<10) {
		t.Errorf("100x cap: %v cap %d", err, gotCap)
	}
}

func FuzzDecodeContent(f *testing.F) {
	f.Add(readTestdata(f, "html.br"), "br")
	f.Add(readTestdata(f, "html.zst"), "zstd")
	f.Add(readTestdata(f, "html.br.zst"), "br, zstd")
	f.Add(gz([]byte("hello")), "gzip")
	f.Add([]byte("x"), "deflate, identity, gzip")
	f.Add(readTestdata(f, "html.br"), "br, br")
	f.Fuzz(func(t *testing.T, data []byte, enc string) {
		fuzzcheck.Run(t, func() {
			codings := parseContentEncoding([]string{enc})
			if len(codings) > 17 {
				t.Fatalf("too many codings: %d", len(codings))
			}
			for _, limit := range []int64{1 << 20, 100} {
				out, err := decodeContent(data, codings, limit)
				if err == nil && len(codings) > 0 && int64(len(out)) > limit {
					t.Fatalf("cap %d exceeded: %d", limit, len(out))
				}
			}
		}, data, enc)
	})
}
