# layout — TODO and known gaps

## Basic implementations (see README.md for details)

- **Multi-column layout** (multicol.go): content is laid out as one column
  and cut into line boxes and monolithic blocks, which are then moved into
  balanced columns. Gaps: a block that straddles a column break keeps
  only its first fragment's box (no box fragments in later columns, so no
  background, border or `box-decoration-break` there). Spanners must be
  direct children. `break-before/after/inside` are ignored, as are RTL
  column order and nested multicol fragmentation. Intrinsic sizes of
  multicol containers ignore the columns.
- **Vertical writing modes** (vertical.go): orthogonal flow roots (a block
  container whose vertical writing-mode differs from its parent's) are
  laid out in a rotated logical space. Gaps: all glyphs are set sideways
  (no upright CJK, `text-orientation` ignored). A horizontal element
  nested inside a vertical one is laid out as vertical. In vertical-lr,
  asymmetric borders and padding of descendants paint mirrored. The
  root's intrinsic size contributions to its parent use its logical
  (horizontal) sizes. Flex/grid/table containers are never orthogonal
  roots, and a vertical root element does not change the viewport scroll
  origin.

## Known gaps

- `box-decoration-break: clone` is ignored (inline fragments are always sliced).
- `text-align: -webkit-center` only centers inline content. It does not
  center block children.
- `vertical-align` on table cells: only top/middle/bottom/baseline (see the
  layout/table gaps).
- Hyphenation (`hyphens: auto`) isn't done. Soft hyphens are break
  opportunities, but no hyphen glyph is drawn.
- `text-overflow: ellipsis` is only handled for LTR lines and only at the
  end of the line (no string values).
- Text shaping is per item with the gfx/text shaper. Arabic has no joining
  forms (gfx/text limitation, see gfx/TODO.md). GSUB support covers
  standard ligatures only.
- Bidi: runs are reordered per line (UAX #9 L2). `unicode-bidi` values
  other than `normal` are treated as `normal` (isolates ≈ embeddings).
- Tab stops are approximated by `tab-size` × space width. They don't snap to
  real tab stops.
- `position: sticky` is basic: it uses the nearest scroll container or the
  viewport and is constrained by the parent's content box. It ignores
  scroll-padding and nested sticky interactions.
- Abspos grid children: `grid-area` names resolve through the line names
  (`a-start`/`a-end`); `span` against an `auto` line resolves to the
  padding edge.
- Scrollbars are classic (15px, 11px for `scrollbar-width: thin`, none for
  `none`) and reserve space for `overflow: scroll` and for overflowing
  `overflow: auto`. Overflowing `auto` boxes need a second layout pass (at
  most 3 passes in total, including the viewport scrollbar guess).
  `scrollbar-gutter` is ignored. Set `layout.ScrollbarSize = 0` for
  overlay scrollbars.
- Filters: `url()` filters are ignored. The other functions are applied to
  the layer image covering the current clip, so a blur at the clip edge
  fades against transparent.
- `mask-border-*` is ignored. `mask-clip: no-clip` clips to the border box.
  SVG `<mask>`/`<clipPath>` references must be in the same document.
- `::first-line` is not applied to `::before`/`::after` content or to
  `::marker`. `::first-letter` does not look inside inline-blocks or table
  cells nested inside the block, and has no `initial-letter`.
- Selection painting covers text only. Replaced elements are not tinted,
  and selected line ends are not extended.
- `background-clip: text` is approximated by the border box.
- `background-blend-mode` composites each layer with the backdrop below it,
  not only with the element's own lower layers.
- Form controls are painted in a fixed light theme. `accent-color` is
  honored. `color-scheme: dark` is not.
- Incremental layout is not implemented: Layout always rebuilds the box tree.
  SetScroll does not need a relayout or a display-list rebuild, because
  spatial nodes are evaluated at paint time.
- HitTest returns elements, never text nodes (TextPositionAt returns text
  positions). For pseudo-element boxes it returns the originating element.

## Implementation limits (robustness)

- Box tree depth is capped at 600 (`maxBoxDepth`). Deeper content is
  flattened into text runs of the last box. Layout recursion is capped at 900.
- At most 2M boxes, 10k floats per BFC and 20k table columns.
- A work budget (64 × boxes + 100k box layouts) turns every further layout
  into an O(1) approximation, so pathological inputs always terminate.
  Nested flex/grid/table items use a per-box layout cache, so normal
  nesting stays linear.
- All lengths are clamped to ±1e7 px and NaN/Inf become 0. Layout and Paint
  recover from internal panics and record them in `Tree.err` (checked by
  the tests).

## Cross-package needs

- svg: none. The hooks `RenderSVG`, `SVGIntrinsicSize`, `SVGHitTest` and
  `RenderSVGDocument` are wired by the embedder (cmd/render, engine). Masks
  and clip paths reuse `RenderSVG` to render `<mask>`/`<clipPath>` children.
- engine: call `Tree.SetScroll(nil, x, y)` and translate the canvas by
  (-scrollX, -scrollY) before `Paint`. Fixed-position content compensates
  for the viewport scroll by itself. The viewport client size (without the
  classic scrollbar) is `ScrollInfo(nil)`'s clientW/clientH. Frame
  hit-testing can use `Tree.FrameAt(x, y)`, which honors transforms, in
  place of `HitTest` plus `BorderBox` (engine/frames.go frameAt).
- style: animations need the `Resolver.Override` hook and
  `Resolver.InvalidateStyles` described in anim/README.md.

## Bugs found in other packages

1. **css: `InitialStyle()` keeps medium border/outline widths with style
   `none`.** css/properties.go:182 (`buildInitialStyle`) stores
   `BorderTopWidth = 3` (and the other sides, plus `OutlineWidth = 3`) while
   the style is `none`. CSS says the computed width is 0 when the style is
   none/hidden. The cascade's fixup zeroes it for elements, but code that
   starts from `InitialStyle()` (anonymous boxes) gets 3px borders.
   Repro: `cs := css.InitialStyle(); fmt.Println(cs.BorderTopWidth, cs.BorderTopStyle)`
   prints `3 none`.
   Workaround: `layout/fc.Border` treats none/hidden as 0.
2. **css/ua.css: `th` is not centered.** css/ua.css:174 has only
   `th { font-weight: bold; }`. The HTML rendering section (and all
   browsers) also apply `text-align: -internal-center` (centered unless an
   author rule changes it). Repro: `<table><tr><th>wide header</th></tr><tr><td>xxxxxxxxxxxxxxxxxxxx</td></tr></table>`
   renders the header left-aligned.
   Workaround: layout/hints.go centers `th` whose text-align equals its
   parent's.
3. **css/ua.css: `table[border]` cells get black borders.** css/ua.css:197-200
   sets `border-width: 1px; border-style: inset` on the cells but no
   color, so the cells use `currentColor` (black). Browsers give them
   `border-color: inherit` (gray, from `table { border-color: gray }`).
   Repro: `<table border=1><tr><td>x</td></tr></table>` shows black inset
   cell borders.
   Workaround in layout/hints.go.
4. **style/css: no HTML presentational hints.** The style system ignores
   `width`/`height` on img/table/td/col, `bgcolor`, `align`, `valign`,
   `cellpadding`, `cellspacing`, `border` on table/img, `hspace`/`vspace`,
   `<font color/face>`, `<body text/bgcolor/background>` and `hr size/color`.
   Repro: `<img src=x width=100>` computes `width: auto`.
   Workaround: layout/hints.go maps them onto a clone of the computed style.
   It cannot tell an author's explicit initial value from the default, so
   the hints apply only while the property still has its initial value.
5. **style: deep documents lose inheritance.** style/style.go:306
   (`maxDepth = 4096`): beyond that depth `Style(n)` is computed with a nil
   parent, so inherited properties reset to their initial values. This is
   not a crash; layout caps the box tree at 600 levels anyway.
6. **gfx: layers cannot apply filters.** gfx.LayerOptions (gfx/canvas.go:900)
   only has Opacity/Op/Mask. CSS `filter` needs a per-layer hook. Layout
   applies the gfx/filter functions to `Canvas.Target()` in place just
   before `PopLayer`, which relies on Target() returning the layer image.

## Requests from integration

Done: frames are painted through `resource.FrameProvider.PaintFrame` at the
replaced element's place in the paint order (paintrepl.go), and
`Tree.FrameAt` / `Tree.ContentBox` support hit-test delegation. The
engine's overlay fallback (engine/frames.go paintFrames) is now disabled.


1. **Paint nested frames through `resource.FrameProvider`.**
   `resource.FrameProvider` (resource/resource.go) is implemented by the
   engine's provider. In `layout/paintrepl.go`, the `case replIframe` branch
   (it currently fills the content box white) should become:
   ```go
   case replIframe:
       if fp, ok := t.res.(resource.FrameProvider); ok && fp.PaintFrame(p.c, b.node, content) {
           break
       }
       p.c.FillRect(content, solid(white))
   ```
   Call it at the replaced element's normal place in the paint order, with
   the current transform, clip and opacity layers applied. That way content
   positioned over an iframe covers it, and transforms/opacity/border-radius
   clipping apply to the frame. `content` is the frame's content box in user
   space. PaintFrame clips to it itself and paints the child document's
   canvas background.
   Until this is done, the engine paints frames that layout did not paint
   (it records PaintFrame calls) as an overlay after `Tree.Paint`, on top of
   everything. That breaks stacking and clipping (for example, a sticky
   header scrolled over an iframe is covered by the iframe).
   `<frame>`/`<frameset>` need the same branch. Frameset layout itself is
   not implemented.

## Site-compat findings

Both fixed: (1) cell content positions were reset by `cellItem.Layout` even
when the item layout cache skipped relayout, so the vertical-align shift
was applied twice (layout/zz_valign_test.go); (2) gfx/text now applies
GSUB ligatures, and layout's font cache is keyed by
`FontDB.Generation()`, so web fonts that arrive after the first layout are
used (the go.dev icons failed for that reason, not only for ligatures).


1. **`vertical-align: middle` (and `bottom`) in table cells is applied
   twice.** Cell content ends up at the bottom of the cell (middle) or below
   it. Repro:
   ```html
   <table style="border:1px solid"><tr>
   <td style="vertical-align:middle;background:#eef"><div><img src="x.png" width=50 height=20></div></td>
   <td style="vertical-align:middle">middle text</td>
   <td>1<br>2<br>3<br>4<br>5<br>6</td></tr></table>
   ```
   Expected: the image and "middle text" are centered vertically. Actual:
   they sit at the bottom edge (offset = 2 × (cell height − content
   height) / 2). Seen on Wikipedia (the ambox "?" icon is drawn 180px
   below its message box, over the article text) and Hacker News (the
   default `vertical-align: middle` of `<td>` together with
   `.title { overflow: hidden }` clips the story titles).
2. **Ligatures (`liga`) are not applied, so icon fonts show their ligature
   names.** This is gfx/text shaping (GSUB lookup type 4), reported here
   because layout drives shaping. Repro: load Material Icons
   (`https://fonts.googleapis.com/css?family=Material+Icons`, a woff2) and
   render `<span class="material-icons">home</span>`. Measured width is
   96px at 24px (4 glyphs) instead of 24px (1 ligature glyph). Seen on
   go.dev: the nav shows "Why Goarrow_drop_down", "Docsarrow_drop_down".

## Performance hot spots (engine pipeline benchmark)

Measured with `go test ./engine -run '^$' -bench 'Pipeline$' -benchtime 5x`
(engine/pipeline_bench_test.go, generated ~5.6k-element stress page,
1280x800, DPR 1, AMD Ryzen 5 8540U; pprof with `-cpuprofile`).

1. **Outer box-shadow clip allocates a canvas-sized mask per box**
   (paintborder.go `paintOuterShadows`). The "hole" path is the border box
   inflated by `far := 1e5`, so `gfx.Canvas.ClipPath` rasterizes an
   anti-aliased mask covering the whole clip box (the full canvas) for
   every box with a shadow. On the stress page (400 small shadowed pills)
   this is 70% of all paint allocations: PaintViewport 84 ms / 69 MB per
   frame, PaintFull (1280x8000 canvas) **10.8 s / 10.7 GB**. Bounding the
   hole by the shadow extent instead fixes it:
   ```go
   far := 0.0
   for _, s := range shadows {
       if !s.Inset {
           far = math.Max(far, math.Abs(s.OffsetX)+math.Abs(s.OffsetY)+math.Max(0, s.Spread)+s.Blur*1.5+2)
       }
   }
   ```
   With that change (tried in a scratch copy): PaintViewport 28 ms / 3.9 MB,
   PaintFull 0.30 s / 29 MB (36x faster). Inset shadows and other
   `ClipPath` users with huge rectangles should be checked the same way.
2. **Culling walks every display item** (paint.go `visibleItem`):
   `inkMargin` + `docRect` run for all ~10k items of the document on every
   Paint, even for a 800 px viewport: 20% of PaintViewport CPU after fix 1
   (inkMargin 6% flat). Cache each item's document-space ink rect per
   paint generation, or keep a coarse y-bucket index of top-level items.
3. **::before/::after styles computed for every element**: `addPseudo`
   (build.go:328) calls `Resolver.PseudoStyle`, which runs a full
   `css.Engine.Compute` (~2 KB ComputedStyle + all-properties loop) for each
   element whenever any `::before`/`::after` rule exists (the UA sheet
   has some), only to find `content: none`. style now has
   `Resolver.PseudoBox(n, p)`, which returns nil without computing when no
   rule targets that pseudo-element of n. Switching addPseudo to it cut
   the Relayout benchmark (cold styles + layout) from ~530 to ~415 ms CPU
   per op (-22%) in a scratch copy.
4. Layout proper (warm style cache) is ~89 ms; the biggest subtrees are
   grid intrinsic sizing (`grid.contentWidths` → `lctx.contribution` →
   `tableWrapperWidth` / `table.IntrinsicWidths`, 22% of Layout), line
   breaking (`runLines`/`lineBreaker.finish`, 11%) and box tree building
   (10%). `lctx.font` map lookups (fontKey struct hashing) show up at 1-2%.
   GC is ~25% of Layout CPU (292k allocations per layout).

5. **Effect groups allocate a layer the size of the whole clip box**
   (paint.go `push` → `gfx.Canvas.PushLayerWith`): every opacity < 1,
   mix-blend-mode, isolation or clip-path group gets an offscreen layer
   covering the current clip (the whole viewport), which `PopLayer` then
   composites pixel by pixel, however small the element is. On the
   engine's tile benchmark page (`BenchmarkScrollFrame/effects`: two
   rotated translucent boxes, one multiply-blended box) a direct 1280x800
   paint takes **73 ms, 15 MB** per frame, ~87% in
   `compositeImage`/`blendBounded`. Clip the layer to the group's ink
   bounds (device-aligned, grown for filters) before pushing it. The
   engine's tile cache hides most of this while scrolling (5.7 ms per
   frame), but every band repaint still pays it.

## Requests from svg

**foreignObject rendering.** svg cannot import layout, so it calls hooks
that the engine will wire to two new layout functions (svg/foreign.go,
svg/README.md):

```go
// PaintForeignObject lays out the child nodes of fo (an SVG
// <foreignObject>, usually HTML elements and text) as an independent block
// formatting context whose containing block is box.W()×box.H() CSS px
// (fo acts like a root: it establishes a stacking context and is the
// containing block for absolute/fixed descendants), and paints it with the
// content box's top-left corner at box.Min. c's current transform maps
// box's coordinate space to device pixels (it may scale, rotate or skew);
// the overflow clip and fo's own opacity/filter/clip/mask are already
// applied by svg. Styles come from r (r.Style(child)); fo's computed style
// is the parent style for inheritance. res is the document's provider.
func PaintForeignObject(c *gfx.Canvas, fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect)

// HitTestForeignObject returns the deepest node (element or text parent)
// under p, given in box's coordinate space, or nil (pointer-events aware,
// like Tree.HitTest).
func HitTestForeignObject(fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect, p geom.Point) *dom.Node
```

Both are called once per paint / hit test of the inline SVG, so cache the
laid-out subtree per `fo` keyed by (`doc.Version`, resolver styles
generation, box size) and keep the work bounded (the same limits as
iframes/replaced content). Nested `<svg>` inside the HTML content should
go through the normal replaced-SVG path (it re-enters svg.Render).
The box tree builder should not create boxes for foreignObject children in
the main tree (the `<svg>` is replaced content).

## Requests from text shaping

gfx/text.Shape is now an OpenType shaper (GSUB/GPOS, script shapers,
variable and color fonts, emoji clusters). The API is backward compatible;
these changes let layout use the new parts.

1. **Pass CSS font features** in `shapeOpts` (layout/fonts.go) through
   `text.ShapeOptions.Features` (`[]text.Feature{Tag, Value}`, applied after
   the defaults, so later entries win):
   - Font variants, in this order, then `font-feature-settings`:
     - `font-variant-ligatures`: common → liga, clig; discretionary → dlig;
       historical → hlig; contextual → calt; `no-*` → the same tags = 0.
       Keep `NoLigatures` for `none`.
     - `font-variant-caps`: small-caps → smcp; all-small-caps → smcp + c2sc;
       petite-caps → pcap; all-petite-caps → pcap + c2pc; unicase → unic;
       titling-caps → titl.
     - `font-variant-numeric`: lining-nums → lnum; oldstyle-nums → onum;
       proportional-nums → pnum; tabular-nums → tnum;
       diagonal-fractions → frac; stacked-fractions → afrc; ordinal → ordn;
       slashed-zero → zero.
     - `font-variant-east-asian`: jis78/83/90/04 → jp78/jp83/jp90/jp04;
       simplified → smpl; traditional → trad; full-width → fwid;
       proportional-width → pwid; ruby → ruby.
     - `font-variant-position`: sub → subs; super → sups.
   - `font-feature-settings` (`cs.FontFeatureSettings`) goes last, verbatim.
   - Synthesized small caps should only be used when the face lacks smcp
     (`text` has no query yet; keep the current behavior until then).
2. **Pass `font-variation-settings`** (`cs.FontVariationSettings`) as
   `ShapeOptions.Variations` (`[]text.Variation{Tag, Value}`). Weight,
   width and slant already go through `FontDB.Match`.
   `font-optical-sizing: auto` is applied automatically (opsz = font size
   in px). For `none`, pass `Variation{"opsz", <axis default>}`; get the
   default from `text.VariationAxes(face)`.
3. **Pass the content language** (the `lang` attribute, inherited) as
   `ShapeOptions.Language` (BCP 47, e.g. "tr", "sr-Latn", "ur"). It selects
   the OpenType language system (Turkish i, Serbian forms, Urdu digits).
   It must be part of any shaping cache key.
4. **Mark offsets.** `text.Glyph` has new `XOffset` and `YOffset` fields
   (GPOS mark and cursive displacement in px, y down). `DrawText` and
   `Glyphs.Path` draw at `X+XOffset, Y+YOffset`.
   - sliceGlyphs, justifyGlyphs and the RTL and tab re-basing in inline.go
     copy whole Glyph structs, so the offsets survive. Keep it that way:
     never rebuild Glyphs from only ID, X and Advance.
   - The paint-band hash in bands.go (around line 516) must also hash
     `g.XOffset` and `g.YOffset`. Otherwise a change in mark position can
     reuse a stale band.
5. **Cluster semantics.**
   - `Glyph.Cluster` is the UTF-8 byte offset of the cluster start.
   - A cluster can span several characters (ligatures, Indic syllables,
     emoji ZWJ sequences, flags, base + marks), and several glyphs can
     share one cluster. Marks have `Advance == 0`.
   - Clusters are monotonic: non-decreasing for LTR, non-increasing for an
     RTL run (visual order), so the `it.cum` loop in inline.go is valid once
     RTL runs are reversed to logical order.
   - Line breaking and `sliceGlyphs` must never split a cluster.
   - justifyGlyphs should widen only the last glyph of a cluster whose
     source byte is a space. It already does this, because space clusters
     are single glyphs.
6. **Caret, selection and DOM offsets.**
   - Use `text.UTF16Offset(s, byteOff)`, `text.ByteOffset(s, u16)` and
     `Glyphs.UTF16Clusters(s)` to convert between glyph clusters and DOM
     (UTF-16) offsets.
   - Inside a multi-character cluster (an "ffi" ligature, an Indic
     conjunct), selection.go should split the cluster advance evenly among
     its grapheme boundaries (`text.GraphemeBoundaries`). Never place a
     caret inside an emoji sequence or a syllable whose glyphs were
     reordered.
7. **Bidi and script.**
   - Shape one bidi level run at a time with `RTL` set, as now.
   - Script itemization and font fallback (including the color emoji font
     for emoji-presentation clusters) happen inside Shape. Pass whole level
     runs; do not split by script or font in layout. Splitting breaks
     Arabic joining and Indic syllables across the split.
   - Arabic joining also crosses inline element boundaries in browsers
     (`<b>` inside a word). To get that, shape the whole text of the
     paragraph's level run once and slice the glyphs per element by cluster,
     instead of shaping each inline item separately.
8. **Color glyphs.** `DrawText` draws COLR/CPAL, CBDT and sbix glyphs
   itself. Do not replace a glyph's paint with the text color for emoji.
   Text-shadow and `color` only affect outline glyphs (and COLR
   foreground-color layers), as in browsers.

## Oracle findings

Differences from headless Chromium found by the differential harness
(`go run ./cmd/oracle -filter <case>`; cases in `testdata/oracle/<case>.html`
+ `.json`, marked `known_failure` so a fix shows up as XPASS — then delete
the `known_failure` line). Viewport 800x800, DPR 1, `layout.ScrollbarSize = 0`.
Rects are border boxes `[x, y, w, h]` in document px, rounded.

- **block/aspect-ratio** — `#c{float:left;height:50px;aspect-ratio:3}` (no
  content): expected `[0,190,150,50]`, actual `[0,190,0,50]`. The
  shrink-to-fit width of a float ignores aspect-ratio with a definite height.
- **sites/video-grid** — grid items `.card{aspect-ratio:16/9}` in
  `repeat(auto-fill,minmax(220px,1fr))` tracks: expected first card
  `[24,24,243,136]` (stretched to the track, height from the ratio),
  actual `[24,24,0,0]`; the grid is 64px tall instead of 337px.
- **block/margin-collapse-empty-block** — `#a{height:10px}` then an empty
  `#e{margin-top:20px;margin-bottom:35px}`: expected `#e` at y=30 (top
  border edge = previous bottom + its own top margin, CSS2 §8.3.1), actual
  y=45. Following content is placed correctly.
- **hit/empty-and-margin-areas** — `<body><a href="/empty"></a><div
  style="margin:20px;height:40px">`: an empty inline with no
  padding/border should only produce a phantom line box, so the div's top
  margin collapses through body. Expected body `[0,20,800,40]` and
  elementFromPoint(5,5) = html; actual body `[0,0,800,80]`, hit = body.
- **block/quirks-body-height** — quirks mode (no doctype),
  `html,body{margin:0}#a{height:50%}`: expected `[0,0,800,400]` (body
  fills the viewport in quirks mode), actual height 0.
- **flex/absolute-child** — `display:flex;position:relative;width:300px;
  height:50px;justify-content:center;align-items:center` with an
  auto-offset `position:absolute` 10x10 child: expected static position
  `[145,20]`, actual `[0,0]`.
- **position/absolute-rtl** — `<div dir=rtl style="position:relative;
  width:300px">` with an auto-offset absolute 40x10 child: expected
  `[260,0,40,10]`, actual `[-40,0,40,10]` (static position must be at the
  inline-start = right edge).
- **sites/form-grid** — `grid-template-columns:120px 1fr;width:400px;
  gap:8px 12px`, `<input>` items (no width): expected `[132,0,268,28]`
  (justify-self:normal stretches non-replaced inputs), actual width 174
  (the input's intrinsic width).
- **hit/block-links** — `<a href="/two"><div style="width:100px;
  height:30px"></div></a>` at y=60: `HitTest(10,70)` returns body instead
  of the div and `LinkAt(10,70)`/`(150,70)` return nil instead of the `<a>`
  (block-in-inline boxes are not hit-testable; Chromium also hits the
  anonymous continuation area: `(150,70)` → `a#b`).
- **Font metric rounding** (inline/strut-line-box, inline/image-baseline-gap,
  inline/inline-block-shrink-to-fit, flex/inline-flex) — Blink rounds the
  primary font's ascent and descent to whole pixels and floors the
  half-leading; we keep them fractional. DejaVu Sans 16px with
  line-height 20px: our baseline is at 15.54px (half-leading 0.6875 +
  ascent 14.85), Chromium's at 15 (0 + 15). A 10x10 inline-block on that
  line: expected `[0,5,10,10]`, actual `[0,6,10,10]`. DejaVu Sans Mono 20px
  inline content area: 23.28px vs Chromium 24px (19+5). A 50px
  inline-block line box: 54px vs 55px. Every text line is affected by up to 1px.
- **overflow/overflow-clip-margin** — `overflow:clip;width:100px` with a
  200px child: expected scrollWidth 200, actual 100 (ScrollInfo).
- **overflow/text-overflow-ellipsis-size** — `width:100px;white-space:
  nowrap;overflow:hidden;text-overflow:ellipsis` with 25 monospace chars at
  20px: expected scrollWidth ≈301 (the same as without ellipsis, which we
  get right), actual 100: the ellipsis truncation shrinks the scrollable
  overflow.
- **paint/hr-inset** — UA `<hr>` (1px inset border, computed colours equal
  in both engines): painted top/bottom border rows are rgb(77,77,77) /
  rgb(192,192,192), Chromium rgb(154,154,154) / rgb(238,238,238). Inset /
  outset shading differs from Blink.
- **paint/list-markers-hr** — `ul{font:16px/20px "DejaVu Sans"}`,
  `li{height:20px}`: Chromium paints a 5x5 disc whose left edge is at
  x=23 and a 5x5 square; ours paints the disc at x≈28 and an 8x9 square.
