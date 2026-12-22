// Package resource defines how rendering code (layout, svg) obtains
// externally loaded resources from the engine without importing it.
package resource

import (
	"image"

	"browser/dom"
	"browser/gfx/text"
)

// Provider is implemented by the engine. All methods must be cheap and
// non-blocking: return ok=false while a resource is loading or broken, and
// the engine re-runs layout/paint when it arrives.
type Provider interface {
	// Image returns a decoded raster image for url (resolved, absolute),
	// requested on behalf of element n (may be nil for CSS backgrounds).
	Image(n *dom.Node, url string) (img image.Image, ok bool)
	// SVGImage returns a parsed standalone SVG document for url.
	SVGImage(url string) (doc *dom.Document, ok bool)
	// Canvas returns the current bitmap of a <canvas> element, or nil.
	Canvas(n *dom.Node) *image.RGBA
	// Fonts returns the font database (system + embedded + @font-face).
	Fonts() *text.FontDB
}

// Null is a Provider with no resources (fonts: a default FontDB).
type Null struct{ DB *text.FontDB }

func (Null) Image(*dom.Node, string) (image.Image, bool) { return nil, false }
func (Null) SVGImage(string) (*dom.Document, bool)      { return nil, false }
func (Null) Canvas(*dom.Node) *image.RGBA                { return nil }
func (n Null) Fonts() *text.FontDB {
	if n.DB == nil {
		return defaultDB()
	}
	return n.DB
}

var shared *text.FontDB

func defaultDB() *text.FontDB {
	if shared == nil {
		shared = text.NewFontDB()
	}
	return shared
}
