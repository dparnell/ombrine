package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"browser/engine"
	"browser/layout"
	"browser/ui"
)

// runText loads target and prints it as a text grid (engine.Doc.TextGrid):
// the page laid out in monospace cells, cols wide, links numbered.
func runText(target string, cols int, timeout time.Duration, scripting, quiet bool, search string) int {
	cols = max(10, min(cols, 1000))
	layout.ScrollbarSize = 0 // no gutter eating grid columns
	cw := engine.TextCellWidth(nil)
	u := ui.ResolveInput(context.Background(), target, search, nil, time.Second)
	p := engine.NewPage(engine.Config{
		Width: int(float64(cols) * cw), Height: 50 * int(engine.TextCellHeight), DPR: 1,
		ScriptingEnabled: scripting,
		OnConsole: func(level, msg string) {
			if !quiet {
				fmt.Fprintf(os.Stderr, "console.%s: %s\n", level, msg)
			}
		},
	})
	defer p.Close()
	p.Navigate(u)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := p.WaitIdle(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "browser: page did not finish loading:", err)
	}
	var g *engine.TextGrid
	dctx, dcancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer dcancel()
	if !p.Do(dctx, func(d *engine.Doc) { g = d.TextGrid() }) || g == nil {
		fmt.Fprintln(os.Stderr, "browser: text rendering failed")
		return 1
	}
	fmt.Print(g.String())
	return 0
}
