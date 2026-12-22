package regexp

import (
	"math/rand"
	stdre "regexp"
	"strings"
	"testing"
)

// genPattern builds a random pattern from a grammar on which ECMAScript
// and Go's leftmost-first (Perl-like) semantics agree for the overall
// match: literals, classes, dot, groups, alternation and quantifiers whose
// bodies cannot match the empty string.
func genPattern(r *rand.Rand, depth int) string {
	atoms := []string{"a", "b", "c", "[ab]", "[^a]", ".", "\\d", "x", "B", "[A-Z]", "\\w", "\\b"}
	var sb strings.Builder
	n := 1 + r.Intn(3)
	for i := 0; i < n; i++ {
		var atom string
		if depth > 0 && r.Intn(4) == 0 {
			alts := []string{genPattern(r, depth-1)}
			for r.Intn(2) == 0 {
				alts = append(alts, genPattern(r, depth-1))
			}
			atom = "(?:" + strings.Join(alts, "|") + ")"
		} else {
			atom = atoms[r.Intn(len(atoms))]
		}
		sb.WriteString(atom)
		if atom == "\\b" {
			continue
		}
		q := []string{"", "", "*", "+", "?", "{1,2}", "{2}", "*?", "+?", "??", "{0,3}?"}[r.Intn(11)]
		sb.WriteString(q)
	}
	return sb.String()
}

func TestDifferentialStd(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	compared := 0
	defer func() { t.Logf("compared %d patterns", compared) }()
	for i := 0; i < 4000; i++ {
		pat := genPattern(r, 2)
		ic := i%2 == 1
		goPat := pat
		if ic {
			goPat = "(?i)" + pat
		}
		goRe, err := stdre.Compile(goPat)
		if err != nil {
			continue
		}
		re, err := Compile(FromString(pat), Flags{IgnoreCase: ic})
		if err != nil {
			t.Fatalf("/%s/: %v", pat, err)
		}
		// Only patterns whose sub-bodies are non-nullable are comparable.
		if hasNullableLoop(pat) {
			continue
		}
		compared++
		for k := 0; k < 5; k++ {
			in := make([]byte, r.Intn(8))
			for j := range in {
				in[j] = "abcxABX1\n"[r.Intn(9)]
			}
			loc := goRe.FindStringIndex(string(in))
			m := re.Exec(FromString(string(in)), 0)
			var got []int
			if m != nil {
				got = []int{m.Indices[0][0], m.Indices[0][1]}
			}
			if (loc == nil) != (got == nil) || (loc != nil && (loc[0] != got[0] || loc[1] != got[1])) {
				t.Errorf("/%s/ on %q: go %v, ours %v", pat, in, loc, got)
			}
		}
	}
}

// hasNullableLoop conservatively detects quantified groups that might
// match empty (where the ECMAScript empty-check semantics differ).
func hasNullableLoop(pat string) bool {
	return strings.Contains(pat, "?)") || strings.Contains(pat, "*)") || strings.Contains(pat, "}?)") ||
		strings.Contains(pat, "?|") || strings.Contains(pat, "*|") || strings.Contains(pat, "(?:|") ||
		strings.Contains(pat, "}|") || strings.Contains(pat, "\\b)") || strings.Contains(pat, "\\b|")
}
