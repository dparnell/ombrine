package html

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

type tokTest struct {
	Description   string          `json:"description"`
	Input         string          `json:"input"`
	Output        [][]any         `json:"output"`
	InitialStates []string        `json:"initialStates"`
	LastStartTag  string          `json:"lastStartTag"`
	DoubleEscaped bool            `json:"doubleEscaped"`
	Errors        json.RawMessage `json:"errors"`
}

var stateByName = map[string]tState{
	"Data state":          sData,
	"PLAINTEXT state":     sPLAINTEXT,
	"RCDATA state":        sRCDATA,
	"RAWTEXT state":       sRAWTEXT,
	"Script data state":   sScriptData,
	"CDATA section state": sCDATASection,
}

// unescapeDouble decodes \uXXXX sequences; ok=false if the result would
// contain a lone surrogate (not representable in Go strings).
func unescapeDouble(s string) (string, bool) {
	var units []uint16
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "\\u") && i+6 <= len(s) {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				units = append(units, uint16(v))
				i += 6
				continue
			}
		}
		r := []rune(s[i:])[0]
		units = append(units, utf16.Encode([]rune{r})...)
		i += len(string(r))
	}
	// check for lone surrogates
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xD800 && u <= 0xDBFF {
			if i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				i++
				continue
			}
			return "", false
		}
		if u >= 0xDC00 && u <= 0xDFFF {
			return "", false
		}
	}
	return string(utf16.Decode(units)), true
}

func tokenizeForTest(input string, state tState, lastStart string, keepCtrl bool) [][]any {
	lim := DefaultLimits()
	lim.MaxTagNameLen = 1 << 20
	lim.MaxAttrNameLen = 1 << 20
	t := newTokenizer(lim, keepCtrl)
	t.state = state
	t.lastStartTag = lastStart
	var out [][]any
	t.emitFn = func(tk *token) {
		switch tk.typ {
		case tkChars:
			if n := len(out); n > 0 && out[n-1][0] == "Character" {
				out[n-1][1] = out[n-1][1].(string) + tk.data
			} else {
				out = append(out, []any{"Character", tk.data})
			}
		case tkStartTag:
			attrs := map[string]any{}
			for _, a := range tk.attrs {
				attrs[a.Name] = a.Value
			}
			if tk.selfClosing {
				out = append(out, []any{"StartTag", tk.name, attrs, true})
			} else {
				out = append(out, []any{"StartTag", tk.name, attrs})
			}
		case tkEndTag:
			out = append(out, []any{"EndTag", tk.name})
		case tkComment:
			out = append(out, []any{"Comment", tk.data})
		case tkPI:
			out = append(out, []any{"ProcessingInstruction", tk.name, tk.data})
		case tkDoctype:
			var name, pub, sys any
			if tk.hasName {
				name = tk.name
			}
			if tk.hasPublic {
				pub = tk.publicID
			}
			if tk.hasSystem {
				sys = tk.systemID
			}
			out = append(out, []any{"DOCTYPE", name, pub, sys, !tk.forceQuirks})
		}
	}
	t.appendInput(input)
	t.closed = true
	t.run()
	return out
}

func normalizeExpected(out [][]any, dbl bool) ([][]any, bool) {
	var res [][]any
	for _, tok := range out {
		cp := make([]any, len(tok))
		copy(cp, tok)
		if dbl {
			for i, v := range cp {
				if s, ok := v.(string); ok {
					u, ok := unescapeDouble(s)
					if !ok {
						return nil, false
					}
					cp[i] = u
				}
				if m, ok := v.(map[string]any); ok {
					nm := map[string]any{}
					for k, vv := range m {
						kk, _ := unescapeDouble(k)
						vs, _ := unescapeDouble(vv.(string))
						nm[kk] = vs
					}
					cp[i] = nm
				}
			}
		}
		if cp[0] == "StartTag" && len(cp) == 4 && cp[3] == false {
			cp = cp[:3]
		}
		if n := len(res); n > 0 && cp[0] == "Character" && res[n-1][0] == "Character" {
			res[n-1][1] = res[n-1][1].(string) + cp[1].(string)
			continue
		}
		res = append(res, cp)
	}
	return res, true
}

func runTokenizerFile(t *testing.T, path string, keepCtrl bool) (pass, total, skipped int, fails []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f map[string][]tokTest
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	for _, tests := range f {
		for _, tt := range tests {
			input := tt.Input
			if tt.DoubleEscaped {
				var ok bool
				input, ok = unescapeDouble(input)
				if !ok {
					skipped++
					continue
				}
			}
			want, ok := normalizeExpected(tt.Output, tt.DoubleEscaped)
			if !ok {
				skipped++
				continue
			}
			states := tt.InitialStates
			if len(states) == 0 {
				states = []string{"Data state"}
			}
			for _, sn := range states {
				total++
				got := tokenizeForTest(input, stateByName[sn], tt.LastStartTag, keepCtrl)
				wj, _ := json.Marshal(want)
				gj, _ := json.Marshal(got)
				if reflect.DeepEqual(string(wj), string(gj)) {
					pass++
				} else {
					fails = append(fails, fmt.Sprintf("%s: %s [%s]\n input: %q\n want: %s\n got:  %s",
						filepath.Base(path), tt.Description, sn, input, wj, gj))
				}
			}
		}
	}
	return
}

// TestTokenizerEmbedded runs the hand-written tokenizer cases in testdata.
func TestTokenizerEmbedded(t *testing.T) {
	files, _ := filepath.Glob("testdata/tokenizer/*.test")
	if len(files) == 0 {
		t.Fatal("no embedded tokenizer tests")
	}
	for _, f := range files {
		p, tot, _, fails := runTokenizerFile(t, f, true)
		for _, m := range fails {
			t.Error(m)
		}
		if p != tot {
			t.Errorf("%s: %d/%d", f, p, tot)
		}
	}
}

// TestHTML5LibTokenizer runs html5lib tokenizer tests from $HTML5LIB_TOKENIZER.
func TestHTML5LibTokenizer(t *testing.T) {
	dir := os.Getenv("HTML5LIB_TOKENIZER")
	if dir == "" {
		t.Skip("set HTML5LIB_TOKENIZER to the html5lib tokenizer directory")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.test"))
	for _, keep := range []bool{true, false} {
		var P, T, S int
		var F []string
		for _, f := range files {
			if strings.HasSuffix(f, "xmlViolation.test") {
				continue
			}
			p, tot, s, fails := runTokenizerFile(t, f, keep)
			P += p
			T += tot
			S += s
			F = append(F, fails...)
		}
		name := "spec-compatible"
		if !keep {
			name = "default policy"
		}
		t.Logf("%s: %d/%d passed (%.2f%%), %d skipped (lone surrogates)", name, P, T, 100*float64(P)/float64(T), S)
		if out := os.Getenv("HTML5LIB_FAILURES"); out != "" {
			os.WriteFile(out+".tok."+strings.ReplaceAll(name, " ", "_"), []byte(strings.Join(F, "\n\n")), 0o644)
		}
	}
}
