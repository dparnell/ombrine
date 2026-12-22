# svg: open issues and cross-package notes

## Needs from other packages (worked around inside svg/)

1. **Presentation attributes are not part of the cascade** (css/style).
   `style/style.go:320` calls `r.Engine.Compute(Element(n), r.inlineDecls(n), parent, ...)`
   with only the `style` attribute; `fill="red"`, `stroke-width="2"`, `transform="..."`,
   `x`, `r`, `d`... on SVG elements never reach css.Engine.
   Repro: `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="red"/></svg>` →
   `style.NewResolver(doc).Style(rect).Fill.Kind` is the initial value (black), not red.
   Workaround: svg/style.go computes SVG element styles itself. It parses presentation
   attributes with `css.ParseDeclarations` and drops any that a matching author rule
   also declares (author index over `r.Sheets()`, with @media/@supports/@layer/@container/@scope
   and shorthand overlap). The rest goes to `r.Engine.Compute` as "inline" declarations
   in front of the style attribute. Specificity 0 at author level is right for everything
   except one rare case: an author rule that declares the property but loses on
   `!important`/layer order from a UA rule.
   **Impact on layout**: `Resolver.Style(svgRoot)` ignores `<svg width="100" height="50">`,
   so layout should size replaced `<svg>` boxes with `svg.IntrinsicSize`, which reads the attributes.
   Fix: add presentation-attribute declarations (spec 0, author origin, before all
   author rules) in style.Resolver / css.Engine for SVG-namespace elements.

2. **No `mask` shorthand in css** (`css/props_def.go:657` only defines `mask-image`).
   Repro: `<rect style="mask: url(#m)"/>` has no effect on the computed style.
   Workaround: svg reads the `mask` presentation attribute directly, and uses
   `MaskImage` when it holds a `url()`. `mask: url(#m)` in a stylesheet is ignored.

3. css resolves `url(#id)` in style sheets against the document URL (`url(doc.svg#id)`).
   svg handles this by accepting same-document absolute URLs in `fragmentID`.
   This is not a bug, but noted for anyone else who resolves paint and clip references.

## Not implemented / known gaps

- SMIL animation (`<animate>`, `<set>`, `<animateTransform>`, `<animateMotion>`): out of scope; static rendering only.
- `<foreignObject>` is not rendered (it would need layout), is not hit-testable and adds nothing to bboxes.
  Inside `<switch>` it can still be chosen as the child to render, which then shows nothing.
- External references in `<use href="other.svg#id">`, paint servers, filters and clips in other documents are unsupported (by design).
  `<image>` and `feImage` do load external rasters/SVGs through `resource.Provider`.
- Filter inputs `BackgroundImage`, `BackgroundAlpha`, `FillPaint` and `StrokePaint` are transparent black (same as Chrome/Firefox for Background*).
- Filters on rotated or skewed content run in a scaled, axis-aligned user space and are then transformed, so
  resolution can differ slightly from browsers. Huge filter regions are rendered at reduced resolution (cap `MaxBufferPixels`).
- `stroke-linejoin: arcs` falls back to miter (as in Chrome). `miter-clip` is supported.
- Text: no bidi reordering inside SVG text beyond the per-run direction, no vertical writing modes, no
  `textLength`/`lengthAdjust`, no `text-overflow`/`inline-size` (SVG 2 auto-wrapped text), no SVG fonts.
  `dominant-baseline`/`alignment-baseline` use font metric approximations (ideographic, mathematical, hanging).
- `enable-background`, `color-profile`, `color-rendering`, `shape-rendering` and `text-rendering` are ignored (always anti-aliased).
- `clip-path` with `<geometry-box>` keywords (e.g. `clip-path: circle() stroke-box`) uses the fill box.
- `vector-effect` values other than `non-scaling-stroke` (`non-scaling-size`, `non-rotation`, `fixed-position`) are ignored.
- `pointer-events: bounding-box` uses the fill bbox. Hit testing on text uses glyph cells, not outlines.
- `requiredFeatures` is ignored (SVG 2 behavior). `requiredExtensions` with any value is false.
- Self-referencing `<image href="self.svg">` renders up to `MaxImageDepth` levels deep; Chrome renders nothing.
- XML: entity references declared in an external DTD are not expanded (see xml/TODO.md).

## Housekeeping

- An accidental `go build ./cmd/svgrender` in the repo root left an 11 MB binary `/home/cde/browser-go/svgrender`.
  It is untracked and safe to delete. It was not removed because file deletion was not allowed.
- `svg/dbg_test.go` is an empty placeholder left from debugging (contains only `package svg`). It can be deleted.
