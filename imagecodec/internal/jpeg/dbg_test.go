package jpeg

import "testing"

// TestUpsampleHelpers checks the fancy upsampling kernels preserve flat
// areas and handle 1- and 2-sample rows.
func TestUpsampleHelpers(t *testing.T) {
	for n := 1; n <= 5; n++ {
		in := make([]byte, n)
		nb := make([]byte, n)
		for i := range in {
			in[i], nb[i] = 77, 77
		}
		out := make([]byte, 2*n)
		h2v1(in, out)
		for i, v := range out {
			if v != 77 {
				t.Fatalf("h2v1 n=%d out[%d]=%d", n, i, v)
			}
		}
		h2v2(in, nb, out)
		for i, v := range out {
			if v != 77 {
				t.Fatalf("h2v2 n=%d out[%d]=%d", n, i, v)
			}
		}
		// Short output buffers must not panic.
		h2v1(in, out[:1])
		h2v2(in, nb[:0], out)
	}
	// A ramp stays monotonic.
	in := []byte{0, 100, 200}
	out := make([]byte, 6)
	h2v1(in, out)
	for i := 1; i < len(out); i++ {
		if out[i] < out[i-1] {
			t.Fatalf("h2v1 not monotonic: %v", out)
		}
	}
}
