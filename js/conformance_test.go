package js

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runTestScript runs src with a print() shim (arguments joined with ToString)
// and returns the printed output.
func runTestScript(t testing.TB, name, src string) string {
	rt := New()
	rt.SetTimeLimit(20 * time.Second)
	var out strings.Builder
	printFn := rt.NewFunction("print", 0, func(rt *Runtime, this Value, args []Value) (Value, error) {
		for i, a := range args {
			if i > 0 {
				out.WriteByte(' ')
			}
			s, err := rt.ToString(a)
			if err != nil {
				return Undefined, err
			}
			out.WriteString(s)
		}
		out.WriteByte('\n')
		return Undefined, nil
	})
	rt.Global().DefineDataProperty("print", printFn.Value(), true, false, true)
	_, err := rt.RunScript(name, src)
	if err == nil {
		err = rt.RunJobsErr()
	}
	if err != nil {
		out.WriteString("Uncaught " + err.Error() + "\n")
	}
	return out.String()
}

func TestConformance(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.js")
	if len(files) == 0 {
		t.Skip("no testdata")
	}
	for _, f := range files {
		f := f
		t.Run(strings.TrimSuffix(filepath.Base(f), ".js"), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(strings.TrimSuffix(f, ".js") + ".out")
			if err != nil {
				t.Fatalf("missing expected output: %v", err)
			}
			got := runTestScript(t, filepath.Base(f), string(src))
			if got != string(want) {
				gl := strings.Split(got, "\n")
				wl := strings.Split(string(want), "\n")
				for i := 0; i < len(gl) || i < len(wl); i++ {
					var g, w string
					if i < len(gl) {
						g = gl[i]
					}
					if i < len(wl) {
						w = wl[i]
					}
					if g != w {
						gw, ww := strings.Fields(g), strings.Fields(w)
						for j := 0; j < len(gw) && j < len(ww); j++ {
							if gw[j] != ww[j] {
								t.Errorf("line %d (%.40s...), field %d:\n got: %q\nwant: %q", i+1, w, j, gw[j], ww[j])
								break
							}
						}
						if len(g) < 400 {
							t.Errorf("line %d:\n got: %q\nwant: %q", i+1, g, w)
						}
						break
					}
				}
			}
		})
	}
}

// TestRealWorldLibraries runs acorn, lodash, js-yaml and esprima (when
// installed system-wide, e.g. Debian's node-* packages) and compares with
// Node's output.
func TestRealWorldLibraries(t *testing.T) {
	for _, f := range []string{"/usr/share/nodejs/acorn/dist/acorn.js", "/usr/share/nodejs/lodash/lodash.js",
		"/usr/share/nodejs/js-yaml/dist/js-yaml.js", "/usr/share/javascript/esprima/esprima.js"} {
		if _, err := os.Stat(f); err != nil {
			t.Skip("library not installed: " + f)
		}
	}
	src, err := os.ReadFile("testdata/realworld/realworld.js")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("testdata/realworld/realworld.out")
	rt := New()
	rt.SetTimeLimit(60 * time.Second)
	var out strings.Builder
	g := rt.Global()
	g.Set(rt, "print", rt.NewFunction("print", 0, func(rt *Runtime, this Value, args []Value) (Value, error) {
		for i, a := range args {
			if i > 0 {
				out.WriteByte(' ')
			}
			s, err := rt.ToString(a)
			if err != nil {
				return Undefined, err
			}
			out.WriteString(s)
		}
		out.WriteByte('\n')
		return Undefined, nil
	}).Value())
	g.Set(rt, "now", rt.NewFunction("now", 0, func(rt *Runtime, this Value, args []Value) (Value, error) {
		return Number(0), nil
	}).Value())
	g.Set(rt, "readFile", rt.NewFunction("readFile", 1, func(rt *Runtime, this Value, args []Value) (Value, error) {
		p, _ := rt.ToString(args[0])
		b, err := os.ReadFile(p)
		if err != nil {
			return Undefined, rt.NewError(GenericError, "%v", err)
		}
		return String(string(b)), nil
	}).Value())
	if _, err := rt.RunScript("realworld.js", string(src)); err != nil {
		t.Fatalf("%v\noutput so far:\n%s", err, out.String())
	}
	if out.String() != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
