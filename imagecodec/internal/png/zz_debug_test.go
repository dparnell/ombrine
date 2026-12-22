package png

import (
	"errors"
	"os"
	"testing"

	"browser/imagecodec/internal/common"
)

// TestInvalidFiles documents the leniency policy on Go's invalid-* PNGs.
func TestInvalidFiles(t *testing.T) {
	strict := opts()
	strict.StrictCRC = true
	cases := []struct {
		name          string
		lenient, strc bool // expect error in lenient / strict mode
	}{
		{"invalid-crc32.png", true, true},   // critical chunk CRC: always an error
		{"invalid-zlib.png", false, true},   // bad Adler-32: only strict
		{"invalid-trunc.png", false, false}, // only the IEND CRC is cut: image complete
		{"invalid-noend.png", false, false}, // missing IEND: image complete
		{"invalid-palette.png", false, false},
	}
	for _, c := range cases {
		d, err := os.ReadFile(testdata + "/" + c.name)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Decode(d, opts())
		if (err != nil) != c.lenient {
			t.Errorf("%s lenient: err=%v", c.name, err)
		}
		if err != nil && !errors.Is(err, common.ErrFormat) {
			t.Errorf("%s: want ErrFormat, got %v", c.name, err)
		}
		_, err = Decode(d, strict)
		if (err != nil) != c.strc {
			t.Errorf("%s strict: err=%v", c.name, err)
		}
	}
}
