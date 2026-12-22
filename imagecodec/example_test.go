package imagecodec_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	stdpng "image/png"

	"browser/imagecodec"
)

func Example() {
	// Make a small PNG (the stdlib encoder is used only to produce input).
	var buf bytes.Buffer
	src := image.NewGray(image.Rect(0, 0, 30, 20))
	for i := range src.Pix {
		src.Pix[i] = byte(i * i * 7) // something that does not compress well
	}
	stdpng.Encode(&buf, src)
	data := buf.Bytes()

	fmt.Println(imagecodec.Sniff(data))
	cfg, format, err := imagecodec.DecodeConfig(bytes.NewReader(data), imagecodec.Limits{})
	fmt.Println(cfg.Width, cfg.Height, format, err)

	// Browsers display partial images: accept ErrTruncated with a non-nil
	// image, reject everything else.
	m, _, err := imagecodec.Decode(bytes.NewReader(data[:len(data)/2]), imagecodec.DefaultLimits())
	if err != nil && !(errors.Is(err, imagecodec.ErrTruncated) && m != nil) {
		fmt.Println("decode failed:", err)
		return
	}
	fmt.Printf("%T %v truncated=%v\n", m, m.Bounds(), errors.Is(err, imagecodec.ErrTruncated))
	// Output:
	// png
	// 30 20 png <nil>
	// *image.Gray (0,0)-(30,20) truncated=true
}
