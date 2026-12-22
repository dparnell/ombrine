package gfx

import (
	"image"
	"io"
	"time"

	"browser/imagecodec"
)

// The default decoder hooks use the project's pure-Go codecs in package
// imagecodec, with gfx's limits.
func codecLimits() imagecodec.Limits {
	return imagecodec.Limits{
		MaxPixels:     MaxImagePixels,
		MaxWidth:      MaxImageDimension,
		MaxHeight:     MaxImageDimension,
		MaxInputBytes: MaxImageBytes,
	}
}

func init() {
	Decoder = func(r io.Reader) (image.Image, string, error) { return imagecodec.Decode(r, codecLimits()) }
	ConfigDecoder = func(r io.Reader) (image.Config, string, error) { return imagecodec.DecodeConfig(r, codecLimits()) }
	AllDecoder = func(r io.Reader) (*Animation, error) {
		a, err := imagecodec.DecodeAll(r, codecLimits())
		if err != nil {
			return nil, err
		}
		out := &Animation{Width: a.Width, Height: a.Height, LoopCount: a.LoopCount}
		for i, f := range a.Frames {
			d := time.Duration(0)
			if i < len(a.Delays) {
				d = a.Delays[i]
			}
			out.Frames = append(out.Frames, AnimationFrame{Image: f, DelayMS: int(d / time.Millisecond)})
		}
		return out, nil
	}
}
