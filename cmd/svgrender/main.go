// Command svgrender renders an SVG file to PNG:
//
//	go run ./cmd/svgrender -w 512 -o out.png file.svg
//	go run ./cmd/svgrender -t 1.5 -o frame.png anim.svg   # SMIL frame at 1.5s
//	go run ./cmd/svgrender -frames 0:2:0.5 -o f.png anim.svg  # f-000.png ...
//
// Raster and SVG images referenced by the document are loaded from data:
// URLs and from local files next to the SVG (no network access).
package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"browser/css"
	"browser/dom"
	"browser/gfx"
	"browser/gfx/text"
	"browser/svg"
	"browser/xml"
)

// fileProvider implements resource.Provider for local files and data URLs.
type fileProvider struct {
	dir   string
	fonts *text.FontDB
	imgs  map[string]image.Image
	docs  map[string]*dom.Document
}

func (p *fileProvider) Fonts() *text.FontDB          { return p.fonts }
func (p *fileProvider) Canvas(*dom.Node) *image.RGBA { return nil }

func (p *fileProvider) load(u string) ([]byte, error) {
	if strings.HasPrefix(u, "data:") {
		return decodeDataURL(u)
	}
	pu, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	if pu.Scheme != "" && pu.Scheme != "file" {
		return nil, errors.New("network access disabled")
	}
	path := pu.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.dir, path)
	}
	path = filepath.Clean(path)
	// Stay inside the document's directory tree.
	if rel, err := filepath.Rel(p.dir, path); err != nil || strings.HasPrefix(rel, "..") {
		return nil, errors.New("outside document directory")
	}
	return os.ReadFile(path)
}

func (p *fileProvider) Image(n *dom.Node, u string) (image.Image, bool) {
	if img, ok := p.imgs[u]; ok {
		return img, img != nil
	}
	p.imgs[u] = nil
	b, err := p.load(u)
	if err != nil {
		return nil, false
	}
	img, _, err := gfx.DecodeImageBytes(b)
	if err != nil {
		return nil, false
	}
	p.imgs[u] = img
	return img, true
}

func (p *fileProvider) SVGImage(u string) (*dom.Document, bool) {
	if d, ok := p.docs[u]; ok {
		return d, d != nil
	}
	p.docs[u] = nil
	b, err := p.load(u)
	if err != nil || gfx.SniffImage(b) != "svg" && !bytes.Contains(b[:min(len(b), 4096)], []byte("<svg")) {
		return nil, false
	}
	doc, err := xml.ParseBytes(b, xml.Options{URL: u, ContentType: "image/svg+xml"})
	if err != nil {
		return nil, false
	}
	p.docs[u] = doc
	return doc, true
}

func decodeDataURL(u string) ([]byte, error) {
	comma := strings.IndexByte(u, ',')
	if comma < 0 {
		return nil, errors.New("bad data url")
	}
	meta, data := u[5:comma], u[comma+1:]
	if strings.HasSuffix(meta, ";base64") {
		data = strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, data)
		if b, err := base64.StdEncoding.DecodeString(data); err == nil {
			return b, nil
		}
		return base64.RawStdEncoding.DecodeString(strings.TrimRight(data, "="))
	}
	s, err := url.PathUnescape(data)
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}

func main() {
	w := flag.Int("w", 0, "output width in px (0 = intrinsic)")
	h := flag.Int("h", 0, "output height in px (0 = from width / intrinsic)")
	out := flag.String("o", "out.png", "output PNG file")
	scale := flag.Float64("scale", 1, "device pixel ratio")
	bg := flag.String("bg", "", "background color (CSS color), default transparent")
	timing := flag.Bool("timing", false, "print timing")
	at := flag.Float64("t", -1, "render SMIL animations at this document time in seconds (default: static, no animation)")
	frames := flag.String("frames", "", "render a frame sequence start:end:step (seconds); output names get -NNN before the extension")
	clicks := flag.String("click", "", "comma-separated element ids receiving a click at time 0 (with -t/-frames)")
	root := flag.String("root", "", "directory that referenced local files may come from (default: the SVG's directory)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: svgrender [-w N] [-h N] [-scale S] [-bg color] -o out.png file.svg\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	in := flag.Arg(0)
	data, err := os.ReadFile(in)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	abs, _ := filepath.Abs(in)
	t0 := time.Now()
	doc, perr := xml.ParseBytes(data, xml.Options{URL: (&url.URL{Scheme: "file", Path: abs}).String(), ContentType: "image/svg+xml"})
	if perr != nil {
		// Browsers show an error page; we report and render what parsed.
		fmt.Fprintln(os.Stderr, "XML parse error:", perr)
	}
	t1 := time.Now()
	dir := filepath.Dir(abs)
	if *root != "" {
		if r, err := filepath.Abs(*root); err == nil {
			dir = r
		}
	}
	res := &fileProvider{dir: dir, fonts: text.NewFontDB(), imgs: map[string]image.Image{}, docs: map[string]*dom.Document{}}
	opt := svg.RenderOptions{Scale: *scale}
	if *bg != "" {
		c, ok := css.ParseColor(*bg)
		if !ok {
			fmt.Fprintln(os.Stderr, "bad -bg color")
			os.Exit(2)
		}
		opt.Background = c
	}
	var times []float64
	if *frames != "" {
		var a, b, st float64
		if _, err := fmt.Sscanf(strings.ReplaceAll(*frames, ":", " "), "%g %g %g", &a, &b, &st); err != nil || st <= 0 || b < a || (b-a)/st > 10000 {
			fmt.Fprintln(os.Stderr, "bad -frames (want start:end:step)")
			os.Exit(2)
		}
		for t := a; t <= b+1e-9; t += st {
			times = append(times, t)
		}
	} else if *at >= 0 {
		times = []float64{*at}
	}
	var img *image.RGBA
	if len(times) == 0 {
		img = svg.RenderDocumentWith(doc, *w, *h, res, opt)
		writePNG(*out, img)
	} else {
		tl := svg.NewTimeline()
		tl.Update(doc, 0)
		for _, id := range strings.Split(*clicks, ",") {
			if id = strings.TrimSpace(id); id != "" {
				if n := doc.GetElementByID(id); n != nil {
					tl.Trigger(n, "click", 0)
				}
			}
		}
		for i, t := range times {
			tl.Update(doc, t)
			o := opt
			o.Timeline = tl
			img = svg.RenderDocumentWith(doc, *w, *h, res, o)
			name := *out
			if *frames != "" {
				ext := filepath.Ext(name)
				name = fmt.Sprintf("%s-%03d%s", strings.TrimSuffix(name, ext), i, ext)
			}
			writePNG(name, img)
		}
	}
	t2 := time.Now()
	if *timing {
		fmt.Fprintf(os.Stderr, "parse %v, render %v, %dx%d\n", t1.Sub(t0), t2.Sub(t1), img.Bounds().Dx(), img.Bounds().Dy())
	}
	if perr != nil {
		os.Exit(3)
	}
}

func writePNG(name string, img *image.RGBA) {
	f, err := os.Create(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f.Close()
}
