package imagecodec

import (
	"bytes"
	"os"
	"testing"
	"testing/iotest"
)

// TestICOIncrementalConfig: DecodeConfig reads input incrementally; for
// ICO the preferred (largest) entry may lie beyond the first chunk, and the
// result must still describe that entry, matching Decode.
func TestICOIncrementalConfig(t *testing.T) {
	d, err := os.ReadFile("testdata/bmp/pil_bmp.ico")
	if err != nil {
		t.Skip("missing vector")
	}
	cfg, f, err := DecodeConfig(iotest.HalfReader(bytes.NewReader(d)), Limits{})
	if err != nil || f != FormatICO {
		t.Fatal(err, f)
	}
	m, _, err := Decode(bytes.NewReader(d), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != m.Bounds().Dx() || cfg.Width != 48 {
		t.Fatalf("config %dx%d, image %v", cfg.Width, cfg.Height, m.Bounds())
	}
}
