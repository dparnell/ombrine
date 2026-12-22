package windows

import (
	"math"
	"os"
	"strconv"
)

const (
	minScale = 0.25
	maxScale = 16
)

func clampScale(s float64) float64 {
	if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
		return 1
	}
	return math.Max(minScale, math.Min(maxScale, s))
}

// envScale returns $BROWSER_SCALE if set to a valid number (it overrides
// the monitor DPI, as on X11).
func envScale() (float64, bool) {
	s := os.Getenv("BROWSER_SCALE")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return clampScale(v), true
}

// scaleFromDPI converts a monitor DPI to a device scale factor.
func scaleFromDPI(dpi uint32) float64 {
	if s, ok := envScale(); ok {
		return s
	}
	if dpi == 0 {
		return 1
	}
	return clampScale(float64(dpi) / 96)
}
