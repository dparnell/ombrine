# imagecodec — known gaps and follow-ups

All decoders are from scratch (no image/png, image/jpeg, image/gif,
x/image/webp, x/image/bmp). Stdlib encoders/decoders appear only in
`_test.go` files as oracles.

## Cross-package notes (for gfx)

- `gfx.DecodeImage` (ARCHITECTURE.md) should become a thin wrapper over
  `imagecodec.Decode` / `DecodeAll` / `DecodeConfig`. The contract text in
  ARCHITECTURE.md still says "via stdlib/x/image"; whoever owns that file
  should update it.
- 16-bit PNGs decode to `*image.Gray16` / `*image.RGBA64` /
  `*image.NRGBA64` (exact). If gfx wants 8-bit only, convert in the
  wrapper (or ask for an option here).
- `Orientation(data)` exposes EXIF orientation (JPEG APP1, WebP EXIF, PNG
  eXIf); nothing is rotated. Layout/gfx must apply it for
  `image-orientation: from-image` (the CSS default).
- Animation delays are reported raw. Browsers clamp tiny GIF delays
  (<= 10 ms -> 100 ms); that policy belongs to the player.

## PNG
- Truncated interlaced images are displayed progressively (completed
  passes replicated into blocks, partial pass rows drawn on top); a
  truncation inside pass 1 leaves undecoded pixels transparent.
- Adler-32 mismatches are ignored unless `Options.StrictCRC`.
- gAMA/cHRM/iCCP/sRGB are not applied (no color management).
- Out-of-range palette indices decode as opaque black (libpng behaviour).

## JPEG
- Arithmetic coding, 12-bit precision, lossless and hierarchical modes:
  `ErrUnsupported`.
- Missing Huffman tables are an error (no default MJPEG tables).
- No DNL marker support (height 0 in SOF is rejected).
- CMYK without an Adobe APP14 marker is assumed inverted (Skia behaviour).
- No ICC handling (CMYK conversion is the naive formula).
- Progressive decoding keeps the full coefficient buffer in memory.

- Sequential JPEGs with one component per scan (non-interleaved color) are
  covered only through shared code paths; no dedicated vector.
- Decoding work is capped at 16 full-image passes (pathological progressive
  files with many tiny scans stop with ErrLimit and a partial image).

## GIF
- Frames without any color table are a format error (some browsers paint
  them black).
- LZW errors end the current frame silently (lenient, like browsers);
  only budget/limit violations are reported.
- The canvas is enlarged to contain the first frame if the logical screen
  is smaller (Chrome behaviour); later frames are clipped.

## WebP
- Loop-filter mode/ref deltas follow libwebp but no test vector exercises
  them (libwebp's encoder never emits them).
- Animation starts from a transparent canvas and disposes to transparent;
  the ANIM background color is ignored (as browsers do).
- A frame outside the canvas, or a VP8X still whose bitstream size differs
  from the canvas, is ErrFormat.
- Truncation inside the first lossy partition, inside VP8L headers, or
  before the image chunk yields ErrTruncated with no partial image.
- Animated frames composite in premultiplied space: up to 2 levels of
  difference from libwebp on translucent blended pixels.
- No dithering, no SIMD. 2000x2000: lossy ~170 ms, lossless ~230 ms.
- vp8/tables.go holds the RFC 6386 constant tables (transcribed; same
  values as golang.org/x/image/vp8, which is not imported).

## BMP / ICO
- BI_JPEG / BI_PNG embedded BMPs, OS/2 Huffman 1D and RLE24: `ErrUnsupported`.
- Color profiles in V5 headers are ignored.
- ICO selection uses directory sizes (largest area, then depth); the
  directory's 8-bit size fields can lie; we fall back to other entries if
  decoding the preferred one fails.
- CUR hotspots are not exposed.

## General
- `DecodeConfig` reads incrementally (4 KiB doubling) and re-parses each
  time; total work is O(n) but a format that needs data far into the file
  (JPEG after a large APP segment, ICO entry at the end) reads that far.
- No streaming/incremental pixel decoding API (input is buffered fully up
  to `Limits.MaxInputBytes`); partial images are produced from whatever
  prefix is available.
