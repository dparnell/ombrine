# layout — TODO and known gaps

## Not implemented (optional per the task)

- **Multi-column layout** (`columns`, `column-count`, `column-width`,
  `column-rule`, `column-span`). Multicol containers lay out as ordinary
  block containers.
- **Writing modes** (`writing-mode: vertical-*`, `text-orientation`, logical
  property mapping for vertical flows). Everything is laid out as
  `horizontal-tb`.

## Known gaps

- `::first-letter` and `::first-line` are not generated.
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
  forms (gfx/text limitation, see gfx/TODO.md).
- Bidi: runs are reordered per line (UAX #9 L2). `unicode-bidi` values
  other than `normal` are treated as `normal` (isolates ≈ embeddings).
- Tab stops are approximated by `tab-size` × space width. They don't snap to
  real tab stops.
- `position: sticky` is basic: it uses the nearest scroll container or the
  viewport and is constrained by the parent's content box. It ignores
  scroll-padding and nested sticky interactions.
- Abspos children of a grid container use the container's padding box. They
  don't use the grid area named by their grid-placement properties (that
  needs line positions from layout/grid).
- Percentage heights on table rows and cells are ignored (layout/table gap).
- Scrollbars are overlay-style: they take no layout space (like macOS /
  mobile). `scrollbar-gutter` is ignored.
- Filters: `url()` filters are ignored. The other functions are applied to
  the layer image covering the current clip, so a blur at the clip edge
  fades against transparent.
- `clip-path` and `mask-image` create stacking contexts but are not applied
  when painting.
- `background-clip: text` is approximated by the border box.
- `background-blend-mode` composites each layer with the backdrop below it,
  not only with the element's own lower layers.
- Form controls are painted in a fixed light theme. `accent-color` is
  honored. `color-scheme: dark` is not.
- Incremental layout is not implemented: Layout always rebuilds the box tree.
  SetScroll does not need a relayout or a display-list rebuild, because
  spatial nodes are evaluated at paint time.
- CaretAt/TextAt (optional in the contract) are not implemented.
- HitTest returns elements, never text nodes. For pseudo-element boxes it
  returns the originating element.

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

- layout/grid: return track line positions in `fc.ContainerResult` so that
  abspos children can use their grid area as containing block. Also add
  `MinW`/`MaxW` to `fc.Container` for auto-repeat intrinsic sizing.
- svg: none. The hooks `RenderSVG`, `SVGIntrinsicSize`, `SVGHitTest` and
  `RenderSVGDocument` are wired by the embedder (cmd/render does it).
- engine: call `Tree.SetScroll(nil, x, y)` and translate the canvas by
  (-scrollX, -scrollY) before `Paint`. Fixed-position content compensates
  for the viewport scroll by itself.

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
