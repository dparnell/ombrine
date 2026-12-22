package css

import (
	_ "embed"
	"sync"
)

//go:embed ua.css
var uaCSS string

const quirksCSS = `
@namespace "http://www.w3.org/1999/xhtml";
img[align=left i] { margin-right: 3px; }
img[align=right i] { margin-left: 3px; }
table {
  font-weight: initial; font-style: initial; font-variant: initial;
  font-size: initial; line-height: initial; white-space: initial; text-align: initial;
}
input:not([type=image i]), textarea { box-sizing: border-box; }
form { margin-block-end: 1em; }
`

var (
	uaOnce     sync.Once
	uaSheet    *Stylesheet
	quirksOnce sync.Once
	quirkSheet *Stylesheet
)

// DefaultUAStylesheet returns the built-in HTML/SVG user-agent style sheet
// (parsed once and shared; callers must not mutate it).
func DefaultUAStylesheet() *Stylesheet {
	uaOnce.Do(func() {
		uaSheet = ParseStylesheet(uaCSS, "", OriginUA)
	})
	return uaSheet
}

// QuirksUAStylesheet returns the extra UA rules that apply in quirks mode.
// The Engine adds it automatically when SetQuirks(true) is used.
func QuirksUAStylesheet() *Stylesheet {
	quirksOnce.Do(func() {
		quirkSheet = ParseStylesheet(quirksCSS, "", OriginUA)
	})
	return quirkSheet
}
