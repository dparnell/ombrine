# css: known gaps and cross-package notes

## Integration notes (for dom / layout / engine glue)

- `css.Element` implementations must be **comparable** (pointer types, or
  small structs wrapping a pointer such as `struct{ a *dom.ElementAdapter }`).
  Identity is used for `:scope`, `:has()`, the nth-index cache and the
  ancestor bloom filter. A typed-nil return from `Parent()` / sibling methods
  is tolerated (treated as nil).
- `ElementState.String()` returns the pseudo-class name ("hover",
  "checked", ...), so a wrapper can map states with
  `adapter.StateByName(s.String())`.
- Optional interfaces an Element may implement:
  - `DirElement{ Dir() string }`: answers `:dir()` (otherwise ancestors'
    `dir` attributes are consulted; `dir=auto` is skipped, so auto-direction
    detection needs `DirElement`).
  - `AttrNSElement{ AttrNS(ns, local string) (string, bool) }`: namespaced
    attribute selectors (`[xlink|href]`).
  - `HTMLElementInDocument{ IsHTML() bool }`: HTML element in an HTML
    document (case-insensitive type/attribute matching). Without it the
    HTML namespace decides. `dom.ElementAdapter` already has all three
    method shapes (Dir via glue if wanted).
- `Lang()` must return the inherited language (nearest `lang`/`xml:lang`,
  or the document's default), `""` if unknown.
- Quirks mode: call `Engine.SetQuirks(true)`; this enables case-insensitive
  class/ID matching and adds the quirks UA sheet (`QuirksUAStylesheet`).
  For `querySelector`, pass `&MatchContext{Scope: el, Quirks: q}` to
  `SelectorList.MatchesContext`.
- Compute top-down: `Engine.Compute(el, inline, parentStyle, PseudoNone)`;
  pseudo-elements use the element's own style as `parent`. The Engine is
  **not** safe for concurrent use (scratch buffers); use one per goroutine.
  `DefaultUAStylesheet()` is shared and must not be mutated.
- Inline declarations passed to `Compute` are compiled lazily and cached in
  the `Declaration` values (the slice elements are mutated). Prefer
  `DeclarationBlock.Declarations()`, which caches the compiled form.
- `@import`: the loader fetches `ImportRule.URL` (already resolved; see also
  `Stylesheet.Imports`), parses it with `ParseStylesheet`, stores it in
  `ImportRule.Sheet`, then calls `Engine.Invalidate()`. Media/supports/layer
  conditions of the import are applied by the Engine.
- After any CSSOM mutation of a sheet's rule list call `Engine.Invalidate()`
  (or `SetSheets` again). `ParseRule` parses text for `insertRule`.
- Container queries: rules inside `@container` apply only when
  `Engine.ContainerQuery(el, rule)` returns true; layout must find the
  query container and evaluate `rule.Condition` (use
  `MediaCondition.EvalSize(w, h)` / `Eval(FeatureEvaluator)`). With a nil
  hook they never apply. Container units (cqw, cqh, ...) resolve against the
  viewport, not the container.
- Lengths: `ComputedStyle` keeps `Length{Value, Unit, Calc}`; after
  computation only px, %, calc(px + %) and keywords (auto, none, normal,
  min-content, max-content, fit-content[(arg)], stretch, content) remain.
  Layout resolves with `l.ResolvePx(percentBase)` or
  `l.Resolve(base, fontSize, rootFontSize, viewport)`.
- Border/outline/column-rule widths are float64 px, already zero when the
  style is none/hidden, snapped per css-values-4 at DPR 1.

## Known gaps

- Colors: gamut mapping for wide-gamut colors is plain clipping (no
  CSS Color 4 OKLCh chroma reduction); computed colors always serialize as
  `rgb()/rgba()` (Chrome keeps `lab()`, `oklch()`, `color()` forms).
- `@property`: `inherits` and `initial-value` are honored; `syntax` is not
  validated and registered properties are not typed (no animation of
  custom properties, no computed-value conversion).
- `@counter-style` rules are parsed but list markers only support the
  predefined counter styles (`symbols()` is approximated).
- `@starting-style` and `@page` rules are parsed/stored but not applied by
  `Compute` (`Engine.PageRules()` exposes @page).
- `@scope` supports `(root) to (limit)` and implicit scopes; scope
  proximity is not part of the cascade order.
- Logical properties/shorthands map to physical ones assuming
  `horizontal-tb` + `ltr` (no writing-mode-dependent mapping).
- Specified-value serialization (`DeclarationBlock`) re-serializes tokens:
  colors/URLs/numbers are not canonicalized as browsers do (e.g. `url(a)`
  not `url("a")`); background-position keywords are normalized to
  percentages/calc.
- Computed `transform` serializes as `matrix()` (3D transforms are flattened
  to 2D; no `matrix3d()`); lists with percentages keep their functions.
- Font-relative units ex/ch/cap/ic/rex/rch use fixed ratios of the font
  size (no font metrics in css).
- `attr()` is only supported inside `content`.
- Shadow DOM: `:host`, `:host()`, `:host-context()`, `::slotted()`,
  `::part()` (+ exportparts) and `:state()` match through the
  `ShadowElement`/`CustomStateElement` interfaces and per-scope rule sets
  (`Engine.SetScopeSheets`). `@keyframes`, `@font-face`, `@property` and
  `@page` inside shadow trees are ignored (only document-level rules
  apply); `:host` inside `:is()`/`:not()` nested in complex selectors is
  matched only in the subject compound. Unknown vendor pseudo-elements
  parse but never match.
- Animations: `ApplyKeyframe` + interpolation helpers are provided; timeline
  management (play state, iteration, fill) is left to the engine. Additive
  composition, `animation-timeline`, scroll/view timelines are ignored.
  Transition of discretely-animatable properties flips at 50%.
- Media queries: `update`, `overflow-*`, `environment-blending`,
  `video-*` features use fixed screen values; `(grid)` is false.
- `@supports font-format(woff2)` is false (no brotli in the allowed deps);
  `font-tech()` is always false.
- The ancestor bloom filter is disabled in quirks mode.
- System colors use fixed Chrome-like light/dark palettes.

## Site-compat findings

Fixed: the `table[border]` rules were removed from css/ua.css. The
presentational hints in style/hints.go already add the outset table
border and the inset cell borders only when `border` parses to a value
above 0.


1. **`<table border="0">` gets borders.** `css/ua.css:196-200`
   (`table[border] { border-style: outset }` and
   `table[border] > ... > :is(td, th) { border-width: 1px; border-style: inset }`)
   apply for any `border` attribute. The HTML standard marks these rules
   "only if border is not equivalent to zero". Repro:
   `<table border="0"><tr><td>x</td></tr></table>` draws a 1px inset border
   around the cell. A fix is `table[border]:not([border="0"])` (or handling
   it in the presentational hints instead). Seen on Hacker News: every
   story cell is boxed.

## Performance hot spots (engine pipeline benchmark)

From `go test ./engine -run '^$' -bench 'Pipeline$/Style'` (5.6k elements
plus ::before/::after/::marker, cold cache, ~134 ms/op, 112 MB/op) with
`-cpuprofile`:

- `Engine.build` is 60% of style CPU (1.13 s of 1.89 s cum in the
  profile). Two parts dominate: the `for _, d := range propsByPriority()`
  loop over every property with `if !w.set` checks (280 ms flat on the
  `!w.set` line alone), and the fresh `&ComputedStyle{}` plus the
  `ResetStyle = initialStyle.ResetStyle` copy (~390 ms, and the GC cost of
  ~2 KB per style: `runtime.scanObject` is 24% of the profile). Iterating
  only the touched winners (already tracked in `e.touched`, sorted by
  priority), and sharing unchanged reset groups between styles, would
  cut most of it.
- `Compute` for `::before`/`::after` with no matching rule still runs the
  full build (43% of style time on the stress page). style.Resolver now
  offers `PseudoBox` (skips the build via `MatchedSelectors` when nothing
  matches), but an early exit in `Compute` (zero entries → inherit-only
  style, cached per parent style) would help every caller.
- `HasPseudoRules` does `ensureIndex` plus a map lookup on every call
  (~2% of Layout); a `[PseudoUnsupported+1]bool` array refreshed in
  `ensureIndex` would be enough.

## Oracle findings

Found by the differential harness against headless Chromium
(`go run ./cmd/oracle -filter <case>`, cases in `testdata/oracle/`, marked
`known_failure`; remove the marker when fixed — the run reports XPASS).

- **css/color-mix** — `color: color-mix(in srgb, rgb(255,0,0) 50%,
  rgb(0,0,255))`: getComputedStyle color is expected
  `color(srgb 0.5 0 0.5)` (CSS Color 5: color-mix results serialize in the
  mixing colour space), actual `rgb(128, 0, 128)`. Same for
  `color-mix(in srgb, rgb(230,230,230) 50%, transparent)` → expected
  `color(srgb 0.9 0.9 0.9 / 0.5)`, actual `rgba(230, 230, 230, 0.5)`.
