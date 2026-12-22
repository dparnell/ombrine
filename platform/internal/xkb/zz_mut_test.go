package xkb

import (
	"math/rand"
	"os"
	"testing"
	"time"
)

// TestMutationStress is an opt-in randomized robustness run (complementing
// FuzzParse, whose minimization of large inputs is slow):
//
//	XKB_STRESS=1 go test -run TestMutationStress ./platform/internal/xkb/
func TestMutationStress(t *testing.T) {
	if os.Getenv("XKB_STRESS") == "" {
		t.Skip("set XKB_STRESS=1")
	}
	var seeds [][]byte
	for _, n := range []string{"us.xkb", "de.xkb", "usru.xkb", "intl.xkb"} {
		b, _ := os.ReadFile("testdata/" + n)
		seeds = append(seeds, b)
	}
	seeds = append(seeds, []byte(commonStyle))
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	deadline := time.Now().Add(60 * time.Second)
	n := 0
	for time.Now().Before(deadline) {
		src := append([]byte(nil), seeds[rng.Intn(len(seeds))]...)
		for k := rng.Intn(20); k >= 0; k-- {
			switch rng.Intn(4) {
			case 0:
				src[rng.Intn(len(src))] = byte(rng.Intn(256))
			case 1:
				i := rng.Intn(len(src))
				src = append(src[:i], src[i+rng.Intn(len(src)-i):]...)
			case 2:
				i, j := rng.Intn(len(src)), rng.Intn(len(src))
				if i > j {
					i, j = j, i
				}
				if j-i > 1000 {
					j = i + 1000
				}
				p := rng.Intn(len(src))
				src = append(src[:p], append(append([]byte(nil), src[i:j]...), src[p:]...)...)
			case 3:
				src[rng.Intn(len(src))] = "{}[]();,=<>\"+"[rng.Intn(13)]
			}
			if len(src) == 0 {
				src = []byte("x")
			}
		}
		start := time.Now()
		km, err := Parse(src)
		if err == nil {
			for _, kc := range km.Keycodes() {
				km.KeySym(kc, 0xff, 1)
			}
		}
		if d := time.Since(start); d > time.Second {
			os.WriteFile(os.TempDir()+"/xkb-slow-input.xkb", src, 0o600)
			t.Fatalf("slow input %v", d)
		}
		n++
	}
	t.Logf("%d inputs", n)
}
