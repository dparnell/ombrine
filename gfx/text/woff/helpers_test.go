package woff

import "browser/gfx/text/internal/brotli"

func brotliDecodeForTest(b []byte, n int) ([]byte, error) { return brotli.Decode(b, n) }
