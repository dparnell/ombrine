package regexp

import (
	"fmt"
	"strings"
	"testing"
)

const U = "\x00undefined"

// execStrings runs pattern/flags on input from start and returns the
// matched strings (U for undefined groups), or nil for no match.
func execStrings(t testing.TB, pattern, flags, input string, start int) ([]string, error) {
	t.Helper()
	f, err := ParseFlags(flags)
	if err != nil {
		return nil, err
	}
	re, err := Compile(FromString(pattern), f)
	if err != nil {
		return nil, err
	}
	in := FromString(input)
	m, err := re.ExecErr(in, start)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, nil
	}
	var out []string
	for _, ix := range m.Indices {
		if ix[0] < 0 {
			out = append(out, U)
		} else {
			out = append(out, ToString(in[ix[0]:ix[1]]))
		}
	}
	return out, nil
}

func fmtRes(r []string) string {
	if r == nil {
		return "null"
	}
	parts := make([]string, len(r))
	for i, s := range r {
		if s == U {
			parts[i] = "undefined"
		} else {
			parts[i] = fmt.Sprintf("%q", s)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// js builds a UTF-16 string from a JS-like source with \uXXXX escapes,
// allowing lone surrogates (which Go strings cannot hold).
func js(s string) []uint16 {
	var out []uint16
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] == '\\' && i+5 < len(r)+0 && i+1 < len(r) && r[i+1] == 'u' && i+5 < len(r)+1 {
			var v uint16
			ok := true
			for k := 2; k < 6; k++ {
				if i+k >= len(r) {
					ok = false
					break
				}
				h := hexVal(r[i+k])
				if h < 0 {
					ok = false
					break
				}
				v = v<<4 | uint16(h)
			}
			if ok {
				out = append(out, v)
				i += 5
				continue
			}
		}
		out = appendUTF16(out, r[i])
	}
	return out
}
