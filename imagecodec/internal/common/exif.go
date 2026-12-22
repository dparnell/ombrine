package common

// ExifOrientation parses a TIFF-structured EXIF blob (starting at the
// "II*\0" / "MM\0*" byte-order mark; a leading "Exif\0\0" is skipped) and
// returns the Orientation tag (0x0112) of IFD0, or 1 if absent/invalid.
// Values are 1..8 as defined by EXIF.
func ExifOrientation(b []byte) int {
	if len(b) >= 6 && string(b[:6]) == "Exif\x00\x00" {
		b = b[6:]
	}
	if len(b) < 8 {
		return 1
	}
	var le bool
	switch string(b[:4]) {
	case "II*\x00":
		le = true
	case "MM\x00*":
		le = false
	default:
		return 1
	}
	u16 := func(off int) (int, bool) {
		if off < 0 || off+2 > len(b) {
			return 0, false
		}
		if le {
			return int(b[off]) | int(b[off+1])<<8, true
		}
		return int(b[off])<<8 | int(b[off+1]), true
	}
	u32 := func(off int) (int64, bool) {
		if off < 0 || off+4 > len(b) {
			return 0, false
		}
		if le {
			return int64(b[off]) | int64(b[off+1])<<8 | int64(b[off+2])<<16 | int64(b[off+3])<<24, true
		}
		return int64(b[off])<<24 | int64(b[off+1])<<16 | int64(b[off+2])<<8 | int64(b[off+3]), true
	}
	ifd, ok := u32(4)
	if !ok || ifd < 8 || ifd > int64(len(b)) {
		return 1
	}
	off := int(ifd)
	n, ok := u16(off)
	if !ok {
		return 1
	}
	off += 2
	for i := 0; i < n && i < 1000; i++ {
		e := off + 12*i
		tag, ok := u16(e)
		if !ok {
			return 1
		}
		if tag != 0x0112 {
			continue
		}
		typ, ok1 := u16(e + 2)
		cnt, ok2 := u32(e + 4)
		if !ok1 || !ok2 || cnt < 1 {
			return 1
		}
		var v int
		switch typ {
		case 3: // SHORT
			v, ok = u16(e + 8)
		case 4: // LONG
			var v64 int64
			v64, ok = u32(e + 8)
			v = int(v64 & 0xffff)
		default:
			return 1
		}
		if !ok || v < 1 || v > 8 {
			return 1
		}
		return v
	}
	return 1
}
