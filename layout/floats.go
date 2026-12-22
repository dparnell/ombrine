package layout

import (
	"math"

	"browser/css"
)

// bfc holds the floats of a block formatting context, in the BFC root's
// border-box coordinates (margin boxes).
type bfc struct {
	floats []fl
}

type fl struct {
	x, y, w, h float64 // margin box
	left       bool
}

const maxFloats = 10000

func (f *bfc) bottom(clear css.Clear) float64 {
	y := math.Inf(-1)
	for _, p := range f.floats {
		if (clear == css.ClearBoth) || (clear == css.ClearLeft && p.left) || (clear == css.ClearRight && !p.left) {
			y = math.Max(y, p.y+p.h)
		}
	}
	return y
}

// band returns the horizontal space [left, right] available at vertical
// band [y, y+h) within container edges [x0, x1].
func (f *bfc) band(y, h, x0, x1 float64) (float64, float64) {
	left, right := x0, x1
	if h <= 0 {
		h = 0.01
	}
	for _, p := range f.floats {
		if p.y+p.h <= y || p.y >= y+h || p.h <= 0 {
			continue
		}
		if p.left {
			left = math.Max(left, p.x+p.w)
		} else {
			right = math.Min(right, p.x)
		}
	}
	return left, right
}

// nextEdge returns the smallest float bottom edge > y (or +Inf).
func (f *bfc) nextEdge(y float64) float64 {
	best := math.Inf(1)
	for _, p := range f.floats {
		b := p.y + p.h
		if b > y && b < best {
			best = b
		}
	}
	return best
}

// hasFloatsBelow reports whether any float extends below y.
func (f *bfc) hasFloatsBelow(y float64) bool {
	for _, p := range f.floats {
		if p.y+p.h > y {
			return true
		}
	}
	return false
}

// place positions a float with margin box w×h, never above minY nor above
// the top of earlier floats, within container edges [x0, x1]. Returns the
// margin-box origin.
func (f *bfc) place(w, h float64, left bool, minY, x0, x1 float64) (float64, float64) {
	y := minY
	for _, p := range f.floats {
		y = math.Max(y, p.y) // §9.5.1 rule 5
	}
	for i := 0; i < len(f.floats)+2; i++ {
		l, r := f.band(y, h, x0, x1)
		if r-l >= w-0.01 || (l == x0 && r == x1) {
			x := l
			if !left {
				x = r - w
			}
			f.add(fl{x, y, w, h, left})
			return x, y
		}
		ny := f.nextEdge(y)
		if math.IsInf(ny, 1) {
			break
		}
		y = ny
	}
	x := x0
	if !left {
		x = x1 - w
	}
	f.add(fl{x, y, w, h, left})
	return x, y
}

func (f *bfc) add(p fl) {
	if len(f.floats) < maxFloats {
		f.floats = append(f.floats, p)
	}
}
