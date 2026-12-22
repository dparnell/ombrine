package gfx

import (
	"image"

	"browser/gfx/filter"
)

// BlurAlpha blurs an alpha mask in place with a Gaussian of standard
// deviation sigma (three box blurs for sigma ≥ 2, exact kernel below).
func BlurAlpha(a *image.Alpha, sigma float64) { filter.BlurAlpha(a, sigma) }
