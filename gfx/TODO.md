# gfx / gfx/text — known gaps and cross-package notes

## Cross-package
- `gfx.DecodeImage` / `DecodeImageAll` call `browser/imagecodec` (Decode, DecodeConfig,
  DecodeAll) through the overridable hooks `gfx.Decoder`, `gfx.ConfigDecoder`,
  `gfx.AllDecoder` (installed in codec.go). Limits: `MaxImagePixels`, `MaxImageDimension`,
  `MaxImageBytes`. SVG is sniffed and returned as `ErrSVGImage` for the svg package.
- `canvas` package: path coordinates for canvas are transformed when added (spec); our
  `Path` is coordinate-agnostic, so `arcTo`/`ellipse` under a non-uniform CTM must be built
  in user space and then `Transform`ed by the canvas package (or kept in user space per
  subpath). Canvas `isPointInPath`/`isPointInStroke` should use `Path.Contains` and
  `StrokeToPath` with the inverse CTM applied to the point.
- `layout`: use `FillRect` (analytic coverage) for borders/backgrounds where possible;
  `RoundRect` + `CornerRadii.Normalized` implement CSS border-radius; box-shadow can be built
  with `RasterizeMask` + `BlurAlpha` + `FillMask`; text decorations from `text.MetricsAt`.
- `svg`: filters live in `gfx/filter` (pixel-space primitives; region/unit resolution and
  primitive chaining are the svg package's job). `RadialGradient.ClampFocalSVG11` for SVG 1.1
  focal clamping; SVG 2 focal circles map directly to the two-circle model. A degenerate SVG
  linear gradient (x1==x2, y1==y2) must be painted by the caller with the last stop color
  (gfx follows canvas and paints nothing). Markers/textPath: `Path.Iterate`,
  `Path.PointAtLength`, `Path.Flatten`.

## gfx
- No row-parallel rasterization/compositing yet (single goroutine per Canvas).
- Gradient colors come from a 1024-entry LUT (hard stops are smeared over ~1/1024 of the
  gradient length); no dithering.
- Shadow offsets are rounded to whole device pixels; shadow blur uses gfx/filter.BlurAlpha.
- DrawImage mipmaps are rebuilt per call (no cache); box-filter reduction only.
- Blend modes and non-source-over Porter-Duff ops use a float32 per-pixel path (correct but
  ~5-10x slower than source-over); source-over uses SWAR integer kernels.
- No conic gradient color-space interpolation options beyond premultiplied/unpremultiplied;
  no CSS `in oklab` style interpolation.
- Stroker: curves are flattened before offsetting (round joins at curve-interior vertices);
  SVG 2 `arcs` join is not implemented (MiterClip is). Dashes on closed paths join the
  wrap-around dash.
- Layers allocate a full RGBA buffer the size of the current clip bounds; depth capped at 64
  (deeper pushes are no-ops that draw directly).
- Mask clips (`ClipPath`) are stored as 8-bit coverage over the clip bounds.

## gfx/text
- No GSUB: ligatures, contextual alternates, small-caps synthesis, and complex-script shaping
  (Arabic joining, Indic reordering) are not implemented; Arabic renders isolated forms.
  Mark positioning relies on the font's zero-advance marks (no GPOS mark attachment).
- Kerning uses x/image/font/sfnt (GPOS pair adjustment "kern" feature for latn/DFLT, or the
  kern table). Go fonts have no kerning data.
- Variable fonts (fvar/gvar) are not supported by sfnt: web-font weight ranges select the
  default instance; color fonts (COLR/CBDT/sbix emoji) render nothing / outline fallback only.
- No hinting; small text is unhinted grayscale AA (no gamma/contrast boost, no LCD AA).
- Glyph masks are positioned at 1/4 px horizontally and whole pixels vertically for
  unrotated text (path rendering otherwise); cache is a global 8192-entry map, cleared when full.
- Synthetic bold does not widen advances.
- Fallback search reads cmap coverage of every indexed system face lazily (one-time cost
  on the first uncovered character); results cached per (rune, weight, style).
- Vertical text (writing-mode vertical-*) metrics/rotation not implemented.

## gfx/text/segment (from its author)
- Bidi L1 trailing-whitespace reset is applied per paragraph, not per laid-out line; layout
  should re-run `BidiLevels` per line or reset trailing whitespace itself.
- Removed bidi characters (embedding controls, BN) take the previous character's level.
- No dictionary-based word breaking for Thai/Lao/Khmer/Myanmar.
- CSS `line-break: loose` == normal; no language-specific CSS Text tailorings.
- Tables generated from local Unicode 15.1 data (gen_tables.go); Unicode 16 needs rule updates.
- No sentence boundaries (UAX #29).

## gfx/text/woff (from its author)
- WOFF metadata/private blocks ignored; WOFF2 hmtx transform only for glyf fonts (CFF with
  that transform is rejected per spec); TTC output always uses a v1.0 header; brotli
  large-window extension rejected; rebuilt glyf is equivalent but not byte-identical.

## gfx/filter (from its author)
- Offset/DropShadow round fractional offsets to pixels; DisplacementMap uses nearest sampling.
- Lighting ignores kernelUnitLength; light positions must be in pixel space.
- ToLinearRGB/ToSRGB use 8-bit LUTs (precision loss in darks).
- Turbulence verified by sanity tests only (no reference image).
- Single-threaded; Morphology vertical pass is cache-unfriendly.
- No feImage, filter region or primitive-chain resolution (svg package).
