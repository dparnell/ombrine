package jpeg

import (
	"bytes"
	stdjpeg "image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// TestSystemFiles decodes JPEGs found under /usr/share (read-only, skipped
// when absent) and compares with image/jpeg as an oracle.
func TestSystemFiles(t *testing.T) {
	var files []string
	for _, pat := range []string{
		"/usr/share/backgrounds/*/*.jpg",
		"/usr/share/matplotlib/mpl-data/sample_data/*.jpg",
		"/usr/share/doc/*/*/*.jpg",
		"/usr/share/doc/*/*/*.jpeg",
		"/usr/share/doc/*/*/*/*.jpg",
		"/usr/share/texlive/texmf-dist/tex/latex/*/*.jpg",
		"/usr/share/desktop-base/*/login/*.jpg",
		"/usr/share/emscripten/test/*.jpg",
		"/usr/share/gnuradio/examples/*/*.jpg",
	} {
		m, _ := filepath.Glob(pat)
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Skip("no system JPEG files")
	}
	if testing.Short() && len(files) > 10 {
		files = files[:10]
	}
	n := 0
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil || st.Size() > 8<<20 {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		ref, stdErr := stdjpeg.Decode(bytes.NewReader(data))
		o := opts()
		o.NoFancyUpsampling = true
		got, err := Decode(data, o)
		if stdErr != nil {
			t.Logf("%s: image/jpeg fails (%v); ours: %v", f, stdErr, err)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if got.Bounds() != ref.Bounds() {
			t.Errorf("%s: bounds %v vs %v", f, got.Bounds(), ref.Bounds())
			continue
		}
		p, md := compare(got, ref)
		if md > 5 || p < 45 {
			t.Errorf("%s: vs image/jpeg PSNR %.1f max diff %d", f, p, md)
		}
		n++
	}
	t.Logf("compared %d system files", n)
}
