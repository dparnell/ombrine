// Command browser is the GUI web browser (X11) and a headless screenshot
// tool.
//
//	browser [URL]                                   open a window
//	browser -headless -w 1280 -h 800 -o out.png [-wait 2s] [-full] URL
//	browser -headless -dump-dom URL
//	browser -text [-cols 100] URL                   page as a text grid
package main

import (
	"context"
	"flag"
	"fmt"
	"image/png"
	"os"
	"os/signal"
	"strings"
	"time"

	"browser/engine"
	"browser/html"
	"browser/netload"
	"browser/ui"
)

func main() {
	headless := flag.Bool("headless", false, "render without a window and write a screenshot")
	width := flag.Int("w", 1280, "viewport width (CSS px)")
	height := flag.Int("h", 800, "viewport height (CSS px)")
	out := flag.String("o", "", "output PNG file (headless)")
	wait := flag.Duration("wait", 0, "extra time to wait after load and idle (headless)")
	timeout := flag.Duration("timeout", 30*time.Second, "maximum time to wait for the page (headless)")
	full := flag.Bool("full", false, "capture the full page height (headless)")
	dumpDOM := flag.Bool("dump-dom", false, "print the serialized DOM after load (headless)")
	scripting := flag.Bool("js", true, "enable JavaScript")
	dpr := flag.Float64("dpr", 1, "device pixel ratio / zoom")
	search := flag.String("search", "internal", "address-bar search: internal (script-free about:search page built from DuckDuckGo results), ddg (plain DuckDuckGo HTML page), or a search URL prefix")
	quiet := flag.Bool("q", false, "do not print console messages")
	dark := flag.Bool("dark", false, "forced dark reading mode (toggle in the GUI with Ctrl+Shift+D)")
	textMode := flag.Bool("text", false, "print the page as a text grid with numbered links (headless)")
	textCols := flag.Int("cols", 100, "text grid width in cells (-text)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: browser [flags] [URL or file]\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	target := strings.Join(flag.Args(), " ")

	if *textMode {
		if target == "" {
			flag.Usage()
			os.Exit(2)
		}
		os.Exit(runText(target, *textCols, *timeout, *scripting, *quiet, *search))
	}
	if *headless || *out != "" || *dumpDOM {
		if target == "" {
			flag.Usage()
			os.Exit(2)
		}
		forcedDark = *dark
		os.Exit(runHeadless(target, *width, *height, *dpr, *out, *wait, *timeout, *full, *dumpDOM, *scripting, *quiet, *search))
	}
	cfg := ui.Config{
		Width: *width, Height: *height, DPR: *dpr, Scripting: *scripting, SearchURL: *search,
		Home: target, Quiet: *quiet, ForcedDark: *dark,
	}
	if err := ui.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "browser:", err)
		os.Exit(1)
	}
}

// forcedDark is the -dark flag for headless mode.
var forcedDark bool

func runHeadless(target string, w, h int, dpr float64, out string, wait, timeout time.Duration, full, dumpDOM, scripting, quiet bool, search string) int {
	u := ui.ResolveInput(context.Background(), target, search, nil, time.Second)
	loader := netload.NewLoader()
	cfg := engine.Config{
		Width: int(float64(w) * dpr), Height: int(float64(h) * dpr), DPR: dpr,
		Loader: loader, ScriptingEnabled: scripting, ForcedDark: forcedDark,
		OnConsole: func(level, msg string) {
			if !quiet {
				fmt.Fprintf(os.Stderr, "console.%s: %s\n", level, msg)
			}
		},
	}
	p := engine.NewPage(cfg)
	defer p.Close()
	p.Navigate(u)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		select {
		case <-sig:
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := p.WaitIdle(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "browser: page did not finish loading:", err)
	}
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	code := 0
	if dumpDOM {
		var s string
		dctx, dcancel := context.WithTimeout(context.Background(), 10*time.Second)
		p.Do(dctx, func(d *engine.Doc) {
			if doc := d.Document(); doc != nil {
				s = html.Serialize(&doc.Node)
			}
		})
		dcancel()
		fmt.Println(s)
	}
	if out != "" {
		var err error
		img, err := p.Snapshot(full)
		if err != nil {
			fmt.Fprintln(os.Stderr, "browser: screenshot failed:", err)
			return 1
		}
		f, err := os.Create(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, "browser:", err)
			return 1
		}
		if err := png.Encode(f, img); err != nil {
			fmt.Fprintln(os.Stderr, "browser:", err)
			code = 1
		}
		if err := f.Close(); err != nil {
			code = 1
		}
	}
	return code
}
