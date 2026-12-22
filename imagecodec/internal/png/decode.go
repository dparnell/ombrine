package png

import (
	"errors"
	"image"
	"image/color"

	"browser/imagecodec/internal/common"
	"browser/imagecodec/internal/inflate"
)

// Adam7 pass parameters: x0, y0, dx, dy.
var adam7 = [7][4]int{
	{0, 0, 8, 8},
	{4, 0, 8, 8},
	{0, 4, 4, 8},
	{2, 0, 4, 4},
	{0, 2, 2, 4},
	{1, 0, 2, 2},
	{0, 1, 1, 2},
}

type pass struct {
	idx            int // Adam7 pass index (0 for non-interlaced)
	x0, y0, dx, dy int
	w, h           int // pass dimensions in pixels
	rowBytes       int // bytes per row excluding the filter byte
}

// passes returns the decoding passes for a w×h image (one pass if not
// interlaced) and the total raw size. Sizes are computed in int64 and the
// caller has already bounded w*h by the limits, so the total fits easily.
func passes(hd *header, w, h int) ([]pass, int64) {
	bpp := int64(hd.bitsPerPixel())
	rb := func(pw int) int { return int((int64(pw)*bpp + 7) / 8) }
	if !hd.interlace {
		r := rb(w)
		return []pass{{0, 0, 0, 1, 1, w, h, r}}, int64(h) * int64(r+1)
	}
	var ps []pass
	var total int64
	for i, a := range adam7 {
		pw := (w - a[0] + a[2] - 1) / a[2]
		ph := (h - a[1] + a[3] - 1) / a[3]
		if pw <= 0 || ph <= 0 {
			continue
		}
		r := rb(pw)
		ps = append(ps, pass{i, a[0], a[1], a[2], a[3], pw, ph, r})
		total += int64(ph) * int64(r+1)
	}
	return ps, total
}

// decodeImage inflates zdata and reconstructs a w×h image in the format
// given by hd. On truncated or corrupt data it returns the partial image
// with an error (ErrTruncated or ErrFormat).
func decodeImage(hd *header, f *file, zdata []byte, w, h int, truncated bool, o *common.Options) (image.Image, error) {
	if err := common.CheckDims(w, h, o.Limits); err != nil {
		return nil, err
	}
	ps, total := passes(hd, w, h)
	if total > int64(1)<<40 || int64(int(total)) != total {
		return nil, common.Errorf(common.ErrLimit, "png: raw size too large")
	}
	want := int(total)
	hint := want
	if lim := 8*len(zdata) + 65536; hint > lim {
		hint = lim
	}
	raw, zerr := inflate.Zlib(zdata, want, true, hint)
	var retErr error
	switch {
	case zerr == nil, errors.Is(zerr, inflate.ErrTooLarge):
		// Complete (extra trailing data beyond the image is ignored).
	case errors.Is(zerr, inflate.ErrChecksum):
		if o.StrictCRC {
			retErr = common.Errorf(common.ErrFormat, "png: zlib checksum mismatch")
		}
	case errors.Is(zerr, inflate.ErrTruncated):
		if len(raw) < want {
			retErr = common.Errorf(common.ErrTruncated, "png: image data truncated")
		} else if truncated && o.StrictCRC {
			retErr = common.Errorf(common.ErrTruncated, "png: zlib trailer missing")
		}
	case errors.Is(zerr, inflate.ErrDictionary):
		return nil, common.Errorf(common.ErrUnsupported, "png: zlib preset dictionary")
	default:
		retErr = common.Errorf(common.ErrFormat, "png: %v", zerr)
	}
	if len(raw) < want && retErr == nil {
		retErr = common.Errorf(common.ErrTruncated, "png: not enough image data")
	}
	if len(raw) == 0 || (len(ps) > 0 && len(raw) < ps[0].rowBytes+1) {
		if retErr == nil {
			retErr = common.Errorf(common.ErrTruncated, "png: no image data")
		}
		return nil, retErr
	}

	out := newSink(hd, f, w, h)
	bppBytes := (hd.bitsPerPixel() + 7) / 8
	maxRow := 0
	for _, p := range ps {
		if p.rowBytes > maxRow {
			maxRow = p.rowBytes
		}
	}
	cur := make([]byte, maxRow)
	prev := make([]byte, maxRow)
	pos := 0
	lastComplete := -1 // adam7 index of the last fully decoded pass
	for _, p := range ps {
		rows, np, ok := decodePass(p, raw, pos, p.h, cur, prev, bppBytes, out)
		if !ok {
			if retErr == nil || errors.Is(retErr, common.ErrTruncated) {
				retErr = common.Errorf(common.ErrFormat, "png: invalid filter type")
			}
		}
		if rows < p.h || !ok {
			if hd.interlace && lastComplete >= 0 && lastComplete < 6 {
				// Progressive display: replicate the decoded passes into
				// the missing pixels, then redraw the partial pass rows.
				replicate(out.image(), adam7Grid[lastComplete])
				decodePass(p, raw, pos, rows, cur, prev, bppBytes, out)
			}
			break
		}
		pos = np
		lastComplete = p.idx
	}
	return out.image(), retErr
}

// adam7Grid gives, after passes 1..k are complete, the spacing of the grid
// of known pixels.
var adam7Grid = [7][2]int{{8, 8}, {4, 8}, {4, 4}, {2, 4}, {2, 2}, {1, 2}, {1, 1}}

// decodePass unfilters up to maxRows rows of pass p starting at raw[pos].
// It returns the rows decoded, the new position, and false on an invalid
// filter type.
func decodePass(p pass, raw []byte, pos, maxRows int, cur, prev []byte, bpp int, out *sink) (int, int, bool) {
	c := cur[:p.rowBytes]
	pr := prev[:p.rowBytes]
	for i := range pr {
		pr[i] = 0
	}
	for r := 0; r < maxRows && r < p.h; r++ {
		if len(raw)-pos < p.rowBytes+1 {
			return r, pos, true
		}
		ft := raw[pos]
		copy(c, raw[pos+1:pos+1+p.rowBytes])
		pos += p.rowBytes + 1
		if !unfilter(ft, c, pr, bpp) {
			return r, pos, false
		}
		out.row(c, p.y0+r*p.dy, p.x0, p.dx, p.w)
		c, pr = pr, c
	}
	return maxRows, pos, true
}

// replicate fills every pixel from the top-left pixel of its grid cell
// (cells of g[0]×g[1] pixels), used for progressive display of truncated
// interlaced images.
func replicate(m image.Image, g [2]int) {
	var pix []byte
	var stride, bpp int
	switch t := m.(type) {
	case *image.Gray:
		pix, stride, bpp = t.Pix, t.Stride, 1
	case *image.Paletted:
		pix, stride, bpp = t.Pix, t.Stride, 1
	case *image.Gray16:
		pix, stride, bpp = t.Pix, t.Stride, 2
	case *image.RGBA:
		pix, stride, bpp = t.Pix, t.Stride, 4
	case *image.NRGBA:
		pix, stride, bpp = t.Pix, t.Stride, 4
	case *image.RGBA64:
		pix, stride, bpp = t.Pix, t.Stride, 8
	case *image.NRGBA64:
		pix, stride, bpp = t.Pix, t.Stride, 8
	default:
		return
	}
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		sy := y - y%g[1]
		for x := 0; x < w; x++ {
			sx := x - x%g[0]
			if sx == x && sy == y {
				continue
			}
			d := y*stride + x*bpp
			s := sy*stride + sx*bpp
			copy(pix[d:d+bpp], pix[s:s+bpp])
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// unfilter reverses the PNG filter of row c in place, given the previous
// (already reconstructed) row pr of equal length.
func unfilter(ft byte, c, pr []byte, bpp int) bool {
	n := len(c)
	if len(pr) < n {
		return false
	}
	pr = pr[:n]
	switch ft {
	case 0:
	case 1:
		for i := bpp; i < n; i++ {
			c[i] += c[i-bpp]
		}
	case 2:
		for i := 0; i < n; i++ {
			c[i] += pr[i]
		}
	case 3:
		for i := 0; i < bpp && i < n; i++ {
			c[i] += pr[i] / 2
		}
		for i := bpp; i < n; i++ {
			c[i] += byte((int(c[i-bpp]) + int(pr[i])) / 2)
		}
	case 4:
		for i := 0; i < bpp && i < n; i++ {
			c[i] += pr[i]
		}
		for i := bpp; i < n; i++ {
			a, b, cc := int(c[i-bpp]), int(pr[i]), int(pr[i-bpp])
			p := a + b - cc
			pa, pb, pc := abs(p-a), abs(p-b), abs(p-cc)
			switch {
			case pa <= pb && pa <= pc:
				c[i] += byte(a)
			case pb <= pc:
				c[i] += byte(b)
			default:
				c[i] += byte(cc)
			}
		}
	default:
		return false
	}
	return true
}

// sink receives reconstructed rows and writes them into the output image.
type sink struct {
	hd    *header
	w, h  int
	gray  *image.Gray
	g16   *image.Gray16
	rgba  *image.RGBA
	nrgba *image.NRGBA
	r64   *image.RGBA64
	n64   *image.NRGBA64
	pal   *image.Paletted
	f     *file
	// transparency key (raw sample values), -1 if none
	tg      int
	tr, tgg int
	tb      int
	maxIdx  int
	palLen  int
	scale   byte
	depth   int
	hasTRNS bool
}

func newSink(hd *header, f *file, w, h int) *sink {
	s := &sink{hd: hd, w: w, h: h, f: f, tg: -1, depth: hd.depth, hasTRNS: f.hasTRNS}
	r := image.Rect(0, 0, w, h)
	switch hd.depth {
	case 1:
		s.scale = 255
	case 2:
		s.scale = 85
	case 4:
		s.scale = 17
	default:
		s.scale = 1
	}
	if f.hasTRNS {
		switch hd.ct {
		case ctGray:
			s.tg = int(f.trns[0])<<8 | int(f.trns[1])
		case ctRGB:
			s.tr = int(f.trns[0])<<8 | int(f.trns[1])
			s.tgg = int(f.trns[2])<<8 | int(f.trns[3])
			s.tb = int(f.trns[4])<<8 | int(f.trns[5])
		}
	}
	switch hd.ct {
	case ctGray:
		switch {
		case hd.depth == 16 && f.hasTRNS:
			s.n64 = image.NewNRGBA64(r)
		case hd.depth == 16:
			s.g16 = image.NewGray16(r)
		case f.hasTRNS:
			s.nrgba = image.NewNRGBA(r)
		default:
			s.gray = image.NewGray(r)
		}
	case ctRGB:
		switch {
		case hd.depth == 16 && f.hasTRNS:
			s.n64 = image.NewNRGBA64(r)
		case hd.depth == 16:
			s.r64 = image.NewRGBA64(r)
		case f.hasTRNS:
			s.nrgba = image.NewNRGBA(r)
		default:
			s.rgba = image.NewRGBA(r)
		}
	case ctPalette:
		s.palLen = len(f.palette)
		s.pal = image.NewPaletted(r, nil)
	case ctGrayAlpha, ctRGBA:
		if hd.depth == 16 {
			s.n64 = image.NewNRGBA64(r)
		} else {
			s.nrgba = image.NewNRGBA(r)
		}
	}
	return s
}

func (s *sink) image() image.Image {
	switch {
	case s.gray != nil:
		return s.gray
	case s.g16 != nil:
		return s.g16
	case s.rgba != nil:
		return s.rgba
	case s.nrgba != nil:
		return s.nrgba
	case s.r64 != nil:
		return s.r64
	case s.n64 != nil:
		return s.n64
	case s.pal != nil:
		s.pal.Palette = s.f.paletteModel(s.maxIdx + 1)
		return s.pal
	}
	return nil
}

// sample returns the i-th sub-byte sample of a packed row.
func sample(row []byte, i, depth int) int {
	bit := i * depth
	b := row[bit>>3]
	shift := 8 - depth - bit&7
	return int(b>>uint(shift)) & (1<<uint(depth) - 1)
}

// row writes one reconstructed row (n pixels) to image row y, pixel i going
// to x = x0 + i*dx. Row lengths were derived from n and the pixel format,
// so in-range indexing follows from construction; the explicit length
// checks below make that robust.
func (s *sink) row(c []byte, y, x0, dx, n int) {
	if y < 0 || y >= s.h || n <= 0 || x0+(n-1)*dx >= s.w {
		return
	}
	hd := s.hd
	switch hd.ct {
	case ctGray:
		if hd.depth == 16 {
			if len(c) < 2*n {
				return
			}
			if s.g16 != nil {
				base := s.g16.PixOffset(0, y)
				pix := s.g16.Pix[base : base+2*s.w]
				if dx == 1 && x0 == 0 {
					copy(pix, c[:2*n])
					return
				}
				for i := 0; i < n; i++ {
					x := x0 + i*dx
					pix[2*x], pix[2*x+1] = c[2*i], c[2*i+1]
				}
				return
			}
			base := s.n64.PixOffset(0, y)
			pix := s.n64.Pix[base : base+8*s.w]
			for i := 0; i < n; i++ {
				x := x0 + i*dx
				hi, lo := c[2*i], c[2*i+1]
				a := byte(0xff)
				if int(hi)<<8|int(lo) == s.tg {
					a = 0
				}
				q := pix[8*x : 8*x+8 : 8*x+8]
				q[0], q[1], q[2], q[3], q[4], q[5], q[6], q[7] = hi, lo, hi, lo, hi, lo, a, a
			}
			return
		}
		if (n*hd.depth+7)/8 > len(c) {
			return
		}
		if s.gray != nil {
			base := s.gray.PixOffset(0, y)
			pix := s.gray.Pix[base : base+s.w]
			if hd.depth == 8 {
				if dx == 1 && x0 == 0 {
					copy(pix, c[:n])
					return
				}
				for i := 0; i < n; i++ {
					pix[x0+i*dx] = c[i]
				}
				return
			}
			for i := 0; i < n; i++ {
				pix[x0+i*dx] = byte(sample(c, i, hd.depth)) * s.scale
			}
			return
		}
		base := s.nrgba.PixOffset(0, y)
		pix := s.nrgba.Pix[base : base+4*s.w]
		for i := 0; i < n; i++ {
			var v int
			if hd.depth == 8 {
				v = int(c[i])
			} else {
				v = sample(c, i, hd.depth)
			}
			g := byte(v) * s.scale
			a := byte(0xff)
			if v == s.tg {
				a = 0
			}
			x := x0 + i*dx
			q := pix[4*x : 4*x+4 : 4*x+4]
			q[0], q[1], q[2], q[3] = g, g, g, a
		}
	case ctRGB:
		if hd.depth == 16 {
			if len(c) < 6*n {
				return
			}
			if s.r64 != nil {
				base := s.r64.PixOffset(0, y)
				pix := s.r64.Pix[base : base+8*s.w]
				for i := 0; i < n; i++ {
					x := x0 + i*dx
					q := pix[8*x : 8*x+8 : 8*x+8]
					copy(q[:6], c[6*i:6*i+6])
					q[6], q[7] = 0xff, 0xff
				}
				return
			}
			base := s.n64.PixOffset(0, y)
			pix := s.n64.Pix[base : base+8*s.w]
			for i := 0; i < n; i++ {
				x := x0 + i*dx
				q := pix[8*x : 8*x+8 : 8*x+8]
				p := c[6*i : 6*i+6 : 6*i+6]
				copy(q[:6], p)
				a := byte(0xff)
				if int(p[0])<<8|int(p[1]) == s.tr && int(p[2])<<8|int(p[3]) == s.tgg && int(p[4])<<8|int(p[5]) == s.tb {
					a = 0
				}
				q[6], q[7] = a, a
			}
			return
		}
		if len(c) < 3*n {
			return
		}
		var pix []byte
		if s.rgba != nil {
			base := s.rgba.PixOffset(0, y)
			pix = s.rgba.Pix[base : base+4*s.w]
		} else {
			base := s.nrgba.PixOffset(0, y)
			pix = s.nrgba.Pix[base : base+4*s.w]
		}
		trns := s.nrgba != nil
		for i := 0; i < n; i++ {
			x := x0 + i*dx
			q := pix[4*x : 4*x+4 : 4*x+4]
			p := c[3*i : 3*i+3 : 3*i+3]
			q[0], q[1], q[2], q[3] = p[0], p[1], p[2], 0xff
			if trns && int(p[0]) == s.tr && int(p[1]) == s.tgg && int(p[2]) == s.tb {
				q[3] = 0
			}
		}
	case ctPalette:
		if (n*hd.depth+7)/8 > len(c) {
			return
		}
		base := s.pal.PixOffset(0, y)
		pix := s.pal.Pix[base : base+s.w]
		for i := 0; i < n; i++ {
			var v int
			if hd.depth == 8 {
				v = int(c[i])
			} else {
				v = sample(c, i, hd.depth)
			}
			if v > s.maxIdx {
				s.maxIdx = v
			}
			pix[x0+i*dx] = byte(v)
		}
	case ctGrayAlpha:
		if hd.depth == 16 {
			if len(c) < 4*n {
				return
			}
			base := s.n64.PixOffset(0, y)
			pix := s.n64.Pix[base : base+8*s.w]
			for i := 0; i < n; i++ {
				x := x0 + i*dx
				q := pix[8*x : 8*x+8 : 8*x+8]
				p := c[4*i : 4*i+4 : 4*i+4]
				q[0], q[1], q[2], q[3], q[4], q[5], q[6], q[7] = p[0], p[1], p[0], p[1], p[0], p[1], p[2], p[3]
			}
			return
		}
		if len(c) < 2*n {
			return
		}
		base := s.nrgba.PixOffset(0, y)
		pix := s.nrgba.Pix[base : base+4*s.w]
		for i := 0; i < n; i++ {
			x := x0 + i*dx
			q := pix[4*x : 4*x+4 : 4*x+4]
			g, a := c[2*i], c[2*i+1]
			q[0], q[1], q[2], q[3] = g, g, g, a
		}
	case ctRGBA:
		if hd.depth == 16 {
			if len(c) < 8*n {
				return
			}
			base := s.n64.PixOffset(0, y)
			pix := s.n64.Pix[base : base+8*s.w]
			if dx == 1 && x0 == 0 {
				copy(pix, c[:8*n])
				return
			}
			for i := 0; i < n; i++ {
				x := x0 + i*dx
				copy(pix[8*x:8*x+8], c[8*i:8*i+8])
			}
			return
		}
		if len(c) < 4*n {
			return
		}
		base := s.nrgba.PixOffset(0, y)
		pix := s.nrgba.Pix[base : base+4*s.w]
		if dx == 1 && x0 == 0 {
			copy(pix, c[:4*n])
			return
		}
		for i := 0; i < n; i++ {
			x := x0 + i*dx
			copy(pix[4*x:4*x+4], c[4*i:4*i+4])
		}
	}
}

// toNRGBA converts a decoded frame to 8-bit non-premultiplied RGBA.
func toNRGBA(m image.Image) *image.NRGBA {
	if n, ok := m.(*image.NRGBA); ok {
		return n
	}
	b := m.Bounds()
	dst := image.NewNRGBA(b)
	switch s := m.(type) {
	case *image.RGBA: // only produced opaque by this decoder
		copy(dst.Pix, s.Pix)
		return dst
	case *image.Gray:
		for i, v := range s.Pix {
			dst.Pix[4*i], dst.Pix[4*i+1], dst.Pix[4*i+2], dst.Pix[4*i+3] = v, v, v, 255
		}
		return dst
	case *image.Paletted:
		var pal [256]color.NRGBA
		for i := range pal {
			pal[i] = color.NRGBA{0, 0, 0, 255}
			if i < len(s.Palette) {
				if c, ok := s.Palette[i].(color.NRGBA); ok {
					pal[i] = c
				}
			}
		}
		for i, v := range s.Pix {
			c := pal[v]
			dst.Pix[4*i], dst.Pix[4*i+1], dst.Pix[4*i+2], dst.Pix[4*i+3] = c.R, c.G, c.B, c.A
		}
		return dst
	case *image.NRGBA64:
		for i := 0; i+8 <= len(s.Pix) && 4*(i/8)+4 <= len(dst.Pix); i += 8 {
			j := i / 2
			dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2], dst.Pix[j+3] = s.Pix[i], s.Pix[i+2], s.Pix[i+4], s.Pix[i+6]
		}
		return dst
	case *image.RGBA64: // opaque
		for i := 0; i+8 <= len(s.Pix) && 4*(i/8)+4 <= len(dst.Pix); i += 8 {
			j := i / 2
			dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2], dst.Pix[j+3] = s.Pix[i], s.Pix[i+2], s.Pix[i+4], 255
		}
		return dst
	case *image.Gray16:
		for i := 0; i+2 <= len(s.Pix) && 2*i+4 <= len(dst.Pix); i += 2 {
			v := s.Pix[i]
			j := 2 * i
			dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2], dst.Pix[j+3] = v, v, v, 255
		}
		return dst
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA)
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	return dst
}
