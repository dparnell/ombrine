//go:build linux

package wayland

import (
	"image"
	"math"

	"browser/platform/internal/ptypes"
)

// cursor-shape-v1 shape enum values for our cursors.
var cursorShapes = [ptypes.NumCursors]uint32{
	ptypes.CursorDefault:    1,  // default
	ptypes.CursorPointer:    4,  // pointer
	ptypes.CursorText:       9,  // text
	ptypes.CursorWait:       6,  // wait
	ptypes.CursorCrosshair:  8,  // crosshair
	ptypes.CursorMove:       13, // move
	ptypes.CursorProgress:   5,  // progress
	ptypes.CursorHelp:       3,  // help
	ptypes.CursorNotAllowed: 15, // not-allowed
	ptypes.CursorEWResize:   26, // ew-resize
	ptypes.CursorNSResize:   27, // ns-resize
	ptypes.CursorNESWResize: 28, // nesw-resize
	ptypes.CursorNWSEResize: 29, // nwse-resize
	ptypes.CursorGrab:       16, // grab
	ptypes.CursorNone:       0,  // hidden: set_cursor with a null surface
}

// SetCursor changes the pointer shape over the window.
func (w *Window) SetCursor(cur ptypes.Cursor) {
	if cur < 0 || int(cur) >= ptypes.NumCursors {
		cur = ptypes.CursorDefault
	}
	in := w.inp.Load()
	if in == nil {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.cursor == cur {
		return
	}
	in.cursor = cur
	if in.inside {
		in.applyCursorLocked()
	}
}

// applyCursorLocked sets the cursor for the current pointer enter serial.
func (in *input) applyCursorLocked() {
	c := in.w.c
	if in.pointer == nil {
		return
	}
	cur := in.cursor
	serial := in.enterSerial
	if cur == ptypes.CursorNone {
		c.request(in.pointer, opPointerSetCursor, func(m *msg) { m.u32(serial).u32(0).i32(0).i32(0) })
		return
	}
	if in.cursorShape != nil {
		c.request(in.cursorShape, opCursorShapeSetShape, func(m *msg) { m.u32(serial).u32(cursorShapes[cur]) })
		return
	}
	// Drawn cursor on our own surface.
	in.w.mu.Lock()
	scale := int(math.Ceil(in.w.scale))
	compVer := in.w.compositor.version
	in.w.mu.Unlock()
	if compVer < 3 {
		scale = 1
	}
	scale = max(1, min(scale, 4))
	key := cursorKey{cur, scale}
	buf := in.cursorBufs[key]
	if buf == nil {
		img, _ := drawCursor(cur, scale)
		b, err := newShmBuffer(c, in.w.shm, img.Rect.Dx(), img.Rect.Dy(), shmFormatARGB8888, nil)
		if err != nil {
			return
		}
		b.copyARGB(img)
		buf = b
		in.cursorBufs[key] = b
	}
	if in.cursorSurf == nil {
		s, err := c.newObject(ifSurface, in.w.compositor.version, nil)
		if err != nil {
			return
		}
		c.request(in.w.compositor, opCompositorCreateSurface, func(m *msg) { m.u32(s.id) })
		in.cursorSurf = s
	}
	_, hot := drawCursorHotspot(cur)
	s := in.cursorSurf
	if s.version >= 3 {
		c.request(s, opSurfaceSetBufferScale, func(m *msg) { m.i32(int32(scale)) })
	}
	c.request(s, opSurfaceAttach, func(m *msg) { m.u32(buf.obj.id).i32(0).i32(0) })
	c.request(s, opSurfaceDamage, func(m *msg) { m.i32(0).i32(0).i32(cursorSize).i32(cursorSize) })
	c.request(s, opSurfaceCommit, nil)
	c.request(in.pointer, opPointerSetCursor, func(m *msg) {
		m.u32(serial).u32(s.id).i32(int32(hot.X)).i32(int32(hot.Y))
	})
}

type cursorKey struct {
	cur   ptypes.Cursor
	scale int
}

// cursorSize is the logical size of drawn cursors.
const cursorSize = 24

// copyARGB copies a premultiplied-alpha RGBA image into an ARGB8888
// buffer.
func (b *shmBuffer) copyARGB(img *image.RGBA) {
	for y := 0; y < b.h && y < img.Rect.Dy(); y++ {
		for x := 0; x < b.w && x < img.Rect.Dx(); x++ {
			s := img.Pix[img.PixOffset(x, y):]
			d := b.data[y*b.stride+x*4:]
			d[0], d[1], d[2], d[3] = s[2], s[1], s[0], s[3]
		}
	}
}

// --- drawn cursors ---

type pt struct{ x, y float64 }

// shape is a union of primitives in logical cursor coordinates.
type shape struct {
	polys [][]pt
	segs  [][2]pt
	width float64 // stroke width of segs
	rings [][3]float64
}

func (s *shape) inside(x, y float64) bool {
	for _, p := range s.polys {
		if inPoly(p, x, y) {
			return true
		}
	}
	for _, sg := range s.segs {
		if distSeg(sg[0], sg[1], x, y) <= s.width/2 {
			return true
		}
	}
	for _, r := range s.rings { // cx, cy, radius (stroke width = s.width)
		d := math.Hypot(x-r[0], y-r[1])
		if math.Abs(d-r[2]) <= s.width/2 {
			return true
		}
	}
	return false
}

func inPoly(p []pt, x, y float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if (p[i].y > y) != (p[j].y > y) && x < (p[j].x-p[i].x)*(y-p[i].y)/(p[j].y-p[i].y)+p[i].x {
			in = !in
		}
	}
	return in
}

func distSeg(a, b pt, x, y float64) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, ((x-a.x)*dx+(y-a.y)*dy)/l))
	}
	return math.Hypot(x-(a.x+t*dx), y-(a.y+t*dy))
}

func arrowHead(tip, from pt, size float64) []pt {
	dx, dy := tip.x-from.x, tip.y-from.y
	l := math.Hypot(dx, dy)
	if l == 0 {
		return nil
	}
	dx, dy = dx/l, dy/l
	bx, by := tip.x-dx*size, tip.y-dy*size
	return []pt{tip, {bx - dy*size*0.7, by + dx*size*0.7}, {bx + dy*size*0.7, by - dx*size*0.7}}
}

var arrowPoly = []pt{{1, 1}, {1, 18}, {5.5, 14}, {8.5, 20.5}, {11, 19.5}, {8, 13}, {13.5, 13}}

func cursorShape(cur ptypes.Cursor) (shape, image.Point) {
	switch cur {
	case ptypes.CursorText:
		return shape{width: 2, segs: [][2]pt{{{12, 3}, {12, 21}}, {{8, 3}, {16, 3}}, {{8, 21}, {16, 21}}}}, image.Pt(12, 12)
	case ptypes.CursorPointer, ptypes.CursorGrab:
		return shape{polys: [][]pt{
			{{8, 1}, {11, 1}, {11, 9}, {19, 10}, {19, 18}, {16, 22}, {9, 22}, {4, 15}, {4, 12}, {8, 14}},
		}}, image.Pt(9, 1)
	case ptypes.CursorCrosshair:
		return shape{width: 2, segs: [][2]pt{{{12, 2}, {12, 22}}, {{2, 12}, {22, 12}}}}, image.Pt(12, 12)
	case ptypes.CursorMove:
		return shape{width: 2, segs: [][2]pt{{{12, 4}, {12, 20}}, {{4, 12}, {20, 12}}},
			polys: [][]pt{arrowHead(pt{12, 1}, pt{12, 12}, 4), arrowHead(pt{12, 23}, pt{12, 12}, 4),
				arrowHead(pt{1, 12}, pt{12, 12}, 4), arrowHead(pt{23, 12}, pt{12, 12}, 4)}}, image.Pt(12, 12)
	case ptypes.CursorEWResize, ptypes.CursorNSResize, ptypes.CursorNESWResize, ptypes.CursorNWSEResize:
		var a, b pt
		switch cur {
		case ptypes.CursorEWResize:
			a, b = pt{2, 12}, pt{22, 12}
		case ptypes.CursorNSResize:
			a, b = pt{12, 2}, pt{12, 22}
		case ptypes.CursorNESWResize:
			a, b = pt{20, 4}, pt{4, 20}
		default:
			a, b = pt{4, 4}, pt{20, 20}
		}
		return shape{width: 2, segs: [][2]pt{{a, b}},
			polys: [][]pt{arrowHead(a, b, 5), arrowHead(b, a, 5)}}, image.Pt(12, 12)
	case ptypes.CursorWait, ptypes.CursorProgress:
		return shape{polys: [][]pt{{{6, 2}, {18, 2}, {12, 12}}, {{12, 12}, {18, 22}, {6, 22}}}}, image.Pt(12, 12)
	case ptypes.CursorNotAllowed:
		return shape{width: 3, rings: [][3]float64{{12, 12, 8}}, segs: [][2]pt{{{6.5, 17.5}, {17.5, 6.5}}}}, image.Pt(12, 12)
	case ptypes.CursorHelp:
		return shape{polys: [][]pt{arrowPoly}, width: 2, rings: [][3]float64{{18, 18, 3}}}, image.Pt(1, 1)
	}
	return shape{polys: [][]pt{arrowPoly}}, image.Pt(1, 1)
}

func drawCursorHotspot(cur ptypes.Cursor) (shape, image.Point) { return cursorShape(cur) }

// drawCursor renders a cursor at an integer scale: black shape with a
// white outline, transparent elsewhere (premultiplied RGBA).
func drawCursor(cur ptypes.Cursor, scale int) (*image.RGBA, image.Point) {
	sh, hot := cursorShape(cur)
	n := cursorSize * scale
	mask := make([]bool, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			mask[y*n+x] = sh.inside((float64(x)+0.5)/float64(scale), (float64(y)+0.5)/float64(scale))
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	border := scale
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			on := mask[y*n+x]
			near := false
			for dy := -border; dy <= border && !near; dy++ {
				for dx := -border; dx <= border; dx++ {
					xx, yy := x+dx, y+dy
					if xx >= 0 && yy >= 0 && xx < n && yy < n && mask[yy*n+xx] {
						near = true
						break
					}
				}
			}
			o := img.PixOffset(x, y)
			switch {
			case on:
				// Interior pixels that touch the outside become outline.
				edge := false
				for dy := -border; dy <= border && !edge; dy++ {
					for dx := -border; dx <= border; dx++ {
						xx, yy := x+dx, y+dy
						if xx < 0 || yy < 0 || xx >= n || yy >= n || !mask[yy*n+xx] {
							edge = true
							break
						}
					}
				}
				if edge && sh.width == 0 {
					copy(img.Pix[o:], []byte{255, 255, 255, 255})
				} else {
					copy(img.Pix[o:], []byte{0, 0, 0, 255})
				}
			case near && sh.width > 0:
				copy(img.Pix[o:], []byte{255, 255, 255, 255})
			}
		}
	}
	return img, hot
}
