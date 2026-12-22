package engine

import (
	"browser/layout"
	"browser/svg"
)

// init connects package svg to layout's inline-SVG and SVG-image hooks.
func init() {
	layout.RenderSVG = svg.Render
	layout.SVGIntrinsicSize = svg.IntrinsicSize
	layout.SVGHitTest = svg.HitTest
	layout.RenderSVGDocument = svg.RenderDocument
}
