// Command jsrun runs JavaScript files with the browser's JS engine.
//
//	go run ./cmd/jsrun file.js [more.js...]
//	go run ./cmd/jsrun -e 'print(1+1)'
//	go run ./cmd/jsrun -m main.mjs   (ES module; imports resolved on disk)
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"browser/js"
)

func main() {
	expr := flag.String("e", "", "evaluate the given source")
	timeout := flag.Duration("timeout", 0, "abort scripts running longer than this (e.g. 5s)")
	mem := flag.Int64("mem", 0, "approximate heap limit in MiB (0 = default)")
	module := flag.Bool("m", false, "run files as ES modules")
	flag.Parse()

	rt := js.New()
	if *timeout > 0 {
		rt.SetTimeLimit(*timeout)
	}
	if *mem > 0 {
		rt.SetMemoryLimit(*mem << 20)
	}
	install(rt)
	rt.SetModuleHost(fsHost{})

	run := func(name, src string) bool {
		var err error
		if *module {
			abs, _ := filepath.Abs(name)
			var p *js.Object
			p, err = rt.RunModule(abs, src)
			if err == nil {
				err = rt.RunJobsErr()
			}
			if err == nil && p != nil {
				if st, v := rt.PromiseState(p); st == "rejected" {
					err = rt.Throw(v)
				}
			}
		} else {
			_, err = rt.RunScript(name, src)
			if err == nil {
				err = rt.RunJobsErr()
			}
		}
		if err != nil {
			report(err)
			return false
		}
		return true
	}
	ok := true
	if *expr != "" {
		ok = run("<eval>", *expr)
	}
	for _, f := range flag.Args() {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if !run(f, string(b)) {
			ok = false
			break
		}
	}
	if !ok {
		os.Exit(1)
	}
}

func report(err error) {
	switch e := err.(type) {
	case *js.Exception:
		fmt.Fprintln(os.Stderr, "Uncaught "+e.Error())
		if e.Stack != "" {
			if i := strings.IndexByte(e.Stack, '\n'); i >= 0 {
				fmt.Fprintln(os.Stderr, e.Stack[i+1:])
			}
		}
	default:
		fmt.Fprintln(os.Stderr, err)
	}
}

func install(rt *js.Runtime) {
	g := rt.Global()
	printFn := rt.NewFunction("print", 0, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = js.Inspect(rt, a)
		}
		fmt.Println(strings.Join(parts, " "))
		return js.Undefined, nil
	})
	g.DefineDataProperty("print", printFn.Value(), true, false, true)
	console := rt.NewObject()
	for _, n := range []string{"log", "info", "warn", "error", "debug"} {
		console.DefineDataProperty(n, printFn.Value(), true, true, true)
	}
	g.DefineDataProperty("console", console.Value(), true, false, true)
	g.DefineDataProperty("readFile", rt.NewFunction("readFile", 1, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		if len(args) == 0 {
			return js.Undefined, rt.NewError(js.TypeError, "readFile: path required")
		}
		p, err := rt.ToString(args[0])
		if err != nil {
			return js.Undefined, err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return js.Undefined, rt.NewError(js.GenericError, "%v", err)
		}
		return js.String(string(b)), nil
	}).Value(), true, false, true)
	start := time.Now()
	g.DefineDataProperty("now", rt.NewFunction("now", 0, func(rt *js.Runtime, this js.Value, args []js.Value) (js.Value, error) {
		return js.Number(float64(time.Since(start).Microseconds()) / 1000), nil
	}).Value(), true, false, true)
}

// fsHost loads modules from the file system, resolving relative
// specifiers against the importing file.
type fsHost struct{}

func (fsHost) ResolveModule(spec, referrer string) (string, error) {
	if filepath.IsAbs(spec) {
		return filepath.Clean(spec), nil
	}
	base := "."
	if referrer != "" {
		base = filepath.Dir(referrer)
	}
	return filepath.Abs(filepath.Join(base, spec))
}

func (fsHost) LoadModule(url string) (string, error) {
	b, err := os.ReadFile(url)
	return string(b), err
}
