package gfx

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
)

// Image decoding is delegated to the pure-Go codecs in package imagecodec
// (owned by another package); codec.go installs them as the default hooks.
// Tests or embedders may replace the hooks.
var (
	// Decoder decodes a complete encoded image.
	Decoder func(r io.Reader) (image.Image, string, error)
	// ConfigDecoder returns dimensions without decoding pixels. When set,
	// DecodeImage checks limits before decoding (decompression-bomb defense).
	ConfigDecoder func(r io.Reader) (image.Config, string, error)
	// AllDecoder decodes all frames of an animated image (GIF/APNG/WebP).
	AllDecoder func(r io.Reader) (*Animation, error)
)

// Image limits enforced by DecodeImage.
var (
	MaxImagePixels    int64 = 1 << 26 // ~67 megapixels
	MaxImageDimension       = 1 << 15
	MaxImageBytes     int64 = 256 << 20
)

var (
	// ErrSVGImage is returned by DecodeImage for SVG documents; the svg
	// package renders those. Test with errors.Is.
	ErrSVGImage = errors.New("gfx: image is SVG")
	// ErrImageTooLarge reports a dimension/pixel/byte limit violation.
	ErrImageTooLarge = errors.New("gfx: image exceeds size limits")
	// ErrNoDecoder means no image decoder hook is installed.
	ErrNoDecoder = errors.New("gfx: no image decoder installed")
	// ErrUnknownFormat means the data is not a recognized image format.
	ErrUnknownFormat = errors.New("gfx: unknown image format")
)

// Animation is a decoded animated image. Each frame is a fully composited
// canvas-sized premultiplied image.
type Animation struct {
	Width, Height int
	Frames        []AnimationFrame
	LoopCount     int // 0 = loop forever, n > 0 = play n times, -1 = play once
}

// AnimationFrame is one frame and its display duration in milliseconds.
type AnimationFrame struct {
	Image   *image.RGBA
	DelayMS int
}

// SniffImage identifies an image format from magic bytes: "png", "jpeg",
// "gif", "webp", "bmp", "ico", "cur", "avif", "svg", or "".
func SniffImage(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "gif"
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	case bytes.HasPrefix(b, []byte("BM")) && len(b) >= 14:
		return "bmp"
	case bytes.HasPrefix(b, []byte{0, 0, 1, 0}):
		return "ico"
	case bytes.HasPrefix(b, []byte{0, 0, 2, 0}):
		return "cur"
	case len(b) >= 12 && string(b[4:8]) == "ftyp" && (string(b[8:12]) == "avif" || string(b[8:12]) == "avis"):
		return "avif"
	}
	if looksLikeSVG(b) {
		return "svg"
	}
	return ""
}

func looksLikeSVG(b []byte) bool {
	if len(b) > 4096 {
		b = b[:4096]
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	b = bytes.TrimLeft(b, " \t\r\n")
	if !bytes.HasPrefix(b, []byte("<")) {
		return false
	}
	lower := bytes.ToLower(b)
	return bytes.Contains(lower, []byte("<svg"))
}

// DecodeImage decodes an image into premultiplied *image.RGBA (returned as
// image.Image). It reads at most MaxImageBytes, rejects SVG with
// ErrSVGImage, checks dimensions with ConfigDecoder BEFORE decoding pixels,
// and converts decoder panics into errors.
func DecodeImage(r io.Reader) (img image.Image, format string, err error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > MaxImageBytes {
		return nil, "", fmt.Errorf("%w: more than %d bytes", ErrImageTooLarge, MaxImageBytes)
	}
	return DecodeImageBytes(data)
}

// DecodeImageBytes is DecodeImage for in-memory data.
func DecodeImageBytes(data []byte) (img image.Image, format string, err error) {
	kind := SniffImage(data)
	if kind == "svg" {
		return nil, "svg", ErrSVGImage
	}
	if Decoder == nil {
		return nil, kind, ErrNoDecoder
	}
	defer func() {
		if rec := recover(); rec != nil {
			img, err = nil, fmt.Errorf("gfx: image decoder panic: %v", rec)
		}
	}()
	if ConfigDecoder != nil {
		cfg, _, err := ConfigDecoder(bytes.NewReader(data))
		if err != nil {
			return nil, kind, err
		}
		if err := checkImageSize(cfg.Width, cfg.Height); err != nil {
			return nil, kind, err
		}
	}
	m, f, err := Decoder(bytes.NewReader(data))
	if err != nil {
		return nil, f, err
	}
	if m == nil {
		return nil, f, ErrUnknownFormat
	}
	b := m.Bounds()
	if err := checkImageSize(b.Dx(), b.Dy()); err != nil {
		return nil, f, err
	}
	return ToRGBA(m), f, nil
}

// DecodeImageAll decodes every frame of an animated image (GIF, APNG,
// animated WebP) via the AllDecoder hook; non-animated images yield one frame.
func DecodeImageAll(data []byte) (anim *Animation, err error) {
	if SniffImage(data) == "svg" {
		return nil, ErrSVGImage
	}
	defer func() {
		if rec := recover(); rec != nil {
			anim, err = nil, fmt.Errorf("gfx: image decoder panic: %v", rec)
		}
	}()
	if AllDecoder == nil {
		m, _, err := DecodeImageBytes(data)
		if err != nil {
			return nil, err
		}
		rgba := m.(*image.RGBA)
		return &Animation{Width: rgba.Rect.Dx(), Height: rgba.Rect.Dy(), Frames: []AnimationFrame{{Image: rgba}}}, nil
	}
	if ConfigDecoder != nil {
		cfg, _, err := ConfigDecoder(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err := checkImageSize(cfg.Width, cfg.Height); err != nil {
			return nil, err
		}
	}
	return AllDecoder(bytes.NewReader(data))
}

func checkImageSize(w, h int) error {
	if w < 0 || h < 0 || w > MaxImageDimension || h > MaxImageDimension || int64(w)*int64(h) > MaxImagePixels {
		return fmt.Errorf("%w: %dx%d", ErrImageTooLarge, w, h)
	}
	return nil
}

// ToRGBA converts any image to premultiplied *image.RGBA with the same
// bounds. An *image.RGBA is returned as is (callers must not mutate it if
// they do not own it).
func ToRGBA(src image.Image) *image.RGBA {
	if src == nil {
		return image.NewRGBA(image.Rectangle{})
	}
	if s, ok := src.(*image.RGBA); ok {
		return s
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > MaxImageDimension || b.Dy() > MaxImageDimension || int64(b.Dx())*int64(b.Dy()) > MaxImagePixels {
		// Unbounded sources (image.Uniform) or oversized images: refuse
		// rather than allocate without limit.
		return image.NewRGBA(image.Rectangle{})
	}
	dst := image.NewRGBA(b)
	w := b.Dx()
	switch s := src.(type) {
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			sp := s.Pix[s.PixOffset(b.Min.X, y):]
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				i := 4 * x
				a := uint32(sp[i+3])
				dp[i] = mul255(uint32(sp[i]), a)
				dp[i+1] = mul255(uint32(sp[i+1]), a)
				dp[i+2] = mul255(uint32(sp[i+2]), a)
				dp[i+3] = uint8(a)
			}
		}
	case *image.YCbCr:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				sx := b.Min.X + x
				yi, ci := s.YOffset(sx, y), s.COffset(sx, y)
				r, g, bb := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = r, g, bb, 255
			}
		}
	case *image.Gray:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			sp := s.Pix[s.PixOffset(b.Min.X, y):]
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				v := sp[x]
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = v, v, v, 255
			}
		}
	case *image.Alpha:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			sp := s.Pix[s.PixOffset(b.Min.X, y):]
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				v := sp[x]
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = v, v, v, v
			}
		}
	case *image.Paletted:
		var pal [256]premul
		for i, c := range s.Palette {
			if i >= 256 {
				break
			}
			pal[i] = toPremul(c)
		}
		n := len(s.Palette)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			sp := s.Pix[s.PixOffset(b.Min.X, y):]
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				p := premul{0, 0, 0, 255}
				if int(sp[x]) < n {
					p = pal[sp[x]]
				}
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = p[0], p[1], p[2], p[3]
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			dp := dst.Pix[dst.PixOffset(b.Min.X, y):]
			for x := 0; x < w; x++ {
				r, g, bb, a := src.At(b.Min.X+x, y).RGBA()
				dp[4*x], dp[4*x+1], dp[4*x+2], dp[4*x+3] = uint8(r>>8), uint8(g>>8), uint8(bb>>8), uint8(a>>8)
			}
		}
	}
	return dst
}

// LuminanceToAlpha converts a premultiplied image to an alpha mask using
// SVG luminance-mask coefficients (linear combination of premultiplied
// sRGB channels: 0.2125 R + 0.7154 G + 0.0721 B).
func LuminanceToAlpha(img *image.RGBA) *image.Alpha {
	b := img.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		sp := img.Pix[img.PixOffset(b.Min.X, y):]
		dp := out.Pix[out.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			r, g, bb := uint32(sp[4*x]), uint32(sp[4*x+1]), uint32(sp[4*x+2])
			dp[x] = uint8((r*13927 + g*46884 + bb*4725 + 32768) >> 16)
		}
	}
	return out
}

// AlphaOf extracts the alpha channel of a premultiplied image as a mask.
func AlphaOf(img *image.RGBA) *image.Alpha {
	b := img.Bounds()
	out := image.NewAlpha(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		sp := img.Pix[img.PixOffset(b.Min.X, y):]
		dp := out.Pix[out.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			dp[x] = sp[4*x+3]
		}
	}
	return out
}
