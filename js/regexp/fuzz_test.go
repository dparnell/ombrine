package regexp

import (
	"testing"
)

func unitsFromBytes(b []byte) []uint16 {
	out := make([]uint16, 0, len(b)/2+1)
	for i := 0; i+1 < len(b); i += 2 {
		out = append(out, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return out
}

// FuzzCompileExec checks that arbitrary patterns, flags and inputs never
// panic or hang, and that match results are well formed.
func FuzzCompileExec(f *testing.F) {
	seeds := []struct {
		pat   string
		flags uint8
		in    string
	}{
		{`(a|b)*c`, 0, "ababc"},
		{`(?<=(\d+)(\d+))$`, 0, "1053"},
		{`(?<n>x)\k<n>`, 1, "xx"},
		{`[\p{L}--[a-z]]`, 32, "aA"},
		{`\p{Script=Greek}+`, 16, "αβγ"},
		{`(a*)*b`, 2, "aaaa"},
		{`^(?:a+|b)*$`, 4, "aaab"},
		{`[\q{abc|d}x-z]`, 32 | 2, "ABC"},
		{`(?i:a)(?-i:b)`, 0, "Ab"},
		{`\u{1F600}.`, 16, "\U0001F600\U0001F601"},
		{`(?=(a))\1*`, 8, "aaa"},
		{`\c[\c_]{,3}\8\0`, 0, "x"},
		{`(?:(?<a>x)|(?<a>y))\k<a>`, 64, "yy"},
	}
	for _, s := range seeds {
		f.Add(s.pat, s.flags, []byte(s.in))
	}
	f.Fuzz(func(t *testing.T, pat string, fl uint8, inBytes []byte) {
		if len(pat) > 512 || len(inBytes) > 2048 {
			return
		}
		flags := Flags{
			Global:      fl&1 != 0,
			IgnoreCase:  fl&2 != 0,
			Multiline:   fl&4 != 0,
			DotAll:      fl&8 != 0,
			Unicode:     fl&16 != 0 && fl&32 == 0,
			UnicodeSets: fl&32 != 0,
			Sticky:      fl&64 != 0,
			HasIndices:  fl&128 != 0,
		}
		// Patterns come both as UTF-8 text and as raw code units.
		for _, p := range [][]uint16{FromString(pat), unitsFromBytes([]byte(pat))} {
			re, err := Compile(p, flags)
			if err != nil {
				if _, ok := err.(*SyntaxError); !ok {
					t.Fatalf("non-SyntaxError: %T %v", err, err)
				}
				continue
			}
			re.SetStepLimit(200000)
			for _, in := range [][]uint16{FromString(string(inBytes)), unitsFromBytes(inBytes)} {
				for _, start := range []int{0, 1, len(in) / 2, len(in)} {
					m, err := re.ExecErr(in, start)
					if err != nil {
						if err != ErrStepLimit && err != ErrBacktrackLimit {
							t.Fatalf("unexpected exec error %v", err)
						}
						continue
					}
					if m == nil {
						continue
					}
					if len(m.Indices) != re.GroupCount()+1 {
						t.Fatalf("indices len %d, groups %d", len(m.Indices), re.GroupCount())
					}
					for i, ix := range m.Indices {
						if ix[0] == -1 && ix[1] == -1 && i > 0 {
							continue
						}
						if ix[0] < 0 || ix[1] < ix[0] || ix[1] > len(in) {
							t.Fatalf("bad indices %v (len %d) for group %d", ix, len(in), i)
						}
					}
					if flags.Sticky && m.Indices[0][0] != start && !(re.unicode && m.Indices[0][0] == start-1) {
						t.Fatalf("sticky match at %d, start %d", m.Indices[0][0], start)
					}
				}
			}
		}
	})
}
