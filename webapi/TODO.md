# webapi TODO

## Bugs and API gaps found in other packages (worked around in webapi)

1. **dom: attribute and character-data mutation records arrive before the
   change.** See `dom/attr.go:333` (`changeAttr`), `:340` (`appendAttr`),
   `:348` (`removeAttrAt`) and `dom/chardata.go:113`. Synchronous
   `Document.AddObserver` callbacks that read the new value see the old one.
   Repro: `d.AddObserver(func(r dom.MutationRecord){ v := r.Target.GetAttr(r.AttributeName) })`
   followed by `el.SetAttribute("x", "new")` gives `v == ""` (or the old
   value). Workaround: webapi defers its attribute handling (`flushAttrs`)
   until the native call returns, the JS entry ends, or trusted dispatch
   starts.
2. **dom: `Document.BaseURL()` rescans the whole tree for `<base>` after
   every mutation** (`dom/document.go:521`, cache keyed on `Version`).
   Any loop that mutates the DOM and resolves URLs (`a.href`,
   `img.src`, `node.baseURI`) becomes quadratic. Repro: 5000 iterations of
   `createElement` + `appendChild` + reading `href` took over 1s.
   Workaround: webapi caches the base URL and invalidates it only when a
   `<base>` element or the document URL changes (`Window.baseURL`).
3. **css: rule declarations cannot be changed in place.** The compiled
   declarations are private (`StyleRule.parsed`, `css/stylesheet.go:108`).
   CSSOM writes (`rule.style.x = ...`, `selectorText = ...`) re-parse the
   rule with `css.ParseRule` and swap it into the parent list. An exported
   `(*StyleRule).SetDecls([]Declaration)` would be cheaper.
4. **style: no mapping from a sheet to its owner node.** `Resolver.Sheets()`
   drops the `<style>`/`<link>` association, and links without a loaded
   sheet are skipped. `document.styleSheets` rebuilds the mapping with a
   heuristic (`documentSheets` in `cssom.go`). An exported
   `Resolver.SheetFor(n *dom.Node) *css.Stylesheet` would fix it.
5. **xml: no serializer is exported.** webapi has its own XML serializer in
   `parser.go` (`XMLSerializer`, `innerHTML` for XML documents).
6. **js: no Go API for ArrayBuffer and typed arrays.** Bytes cross the
   boundary through JS helpers in chunks (`helpers.go`), about 240ms per
   4MB in each direction. `rt.NewArrayBuffer([]byte)` and
   `(*Object).Bytes()` would remove that cost (fetch bodies, canvas
   `ImageData`, Blob).
7. **dom: no shadow DOM.** `attachShadow` is left undefined on purpose,
   so libraries fall back to light DOM. `Element.shadowRoot` is `null`.
8. **dom: range sanitization ignores min/max/step** (`dom/forms.go:96`). It
   clamps to 0–100, so `n.Value()` is wrong for `<input type=range min=10
   max=20>`. Date/time sanitization and `email multiple` are missing too.
   The webapi getters re-sanitize (`forms_input.go`).
9. **dom: `SelectedIndex()` falls back to the first enabled option even
   when nothing is selected** (`dom/forms.go:443`, display size 1). Spec:
   the selectedness setting algorithm runs only on insertion/reset, so
   after `select.value = 'nomatch'` the `selectedIndex` must be -1. Repro:
   `<select><option>a</select>` then `s.value = 'x'; s.selectedIndex`
   gives 0 (should be -1).
10. **canvas: `Encode` accepts `image/jpg` as JPEG** (browsers fall back to
    PNG).

## Requests for the engine

- Call `Window.UpdateRenderingObservers()` once per frame after layout
  (ResizeObserver, IntersectionObserver, `matchMedia` change events).
- Call `Window.ImplicitSubmission(field)` on Enter in a text field. The
  engine's own ActivationHook may call `Window.FormActivation(target, ev)`
  to get webapi's form submission (`requestSubmit` semantics, formdata
  event).
- Dispatch `load`/`error` on `<img>` through `Window.DispatchEvent` after
  `OnImageRequest` (`img.complete`/`decode()` rely on them). Exposing the
  "broken" image state (for example an optional host method) would let
  `drawImage` throw InvalidStateError for broken images.
- Provide the canvas bitmap to the layout resource provider through
  `Window.CanvasBitmap` (webapitest does so via `SetCanvasSource`).

## Known gaps in webapi

- No `storage` event (it needs other windows of the same origin), no
  BroadcastChannel, no MessageChannel or workers (`postMessage` to self
  works).
- `customElements` is a registry only: no upgrades, lifecycle callbacks or
  `is=`.
- Selection: ranges only, nothing rendered. `execCommand` and
  `designMode` are stubs.
- `innerText` is an approximation from computed styles; it ignores CSS
  `text-transform` and table layout rules.
- The CSSOM has no `CSSStyleValue`/Typed OM, no `CSSCounterStyleRule` and
  no `CSSFontFeatureValuesRule`. Constructed sheets passed to
  `adoptedStyleSheets` go through `Resolver.SetExtraSheets`.
- `getComputedStyle` gives resolved (used) values only for
  `width`/`height`. Other properties get computed values (for example a
  percentage margin stays a percentage).
- IntersectionObserver ignores clipping by scroll containers between the
  target and the root, and rootMargin applies to the root only.
- The Web Animations API is stubbed (`element.animate` returns an inert
  Animation and `getAnimations` returns `[]`).
- `document.fonts`/`FontFace` are inert (fonts come from `@font-face` via
  the engine).
- Networking: no ReadableStream (`Response.body` is `null`, bodies are
  buffered), no EventSource, no preflight cache, no SRI, and `keepalive` is
  ignored. CORS after a cross-origin redirect uses the document origin
  instead of `null`. XHR upload progress is simulated. Sync XHR and module
  loading (`import`, `<script type=module src>` via the module loader)
  block the event loop while fetching. WebSocket has no extensions.
- Forms: file inputs never have files (`files` is an empty FileList),
  image-button coordinates are (0,0), validation has no UI, and changing
  an input's `type` does not carry the value across value modes. Media
  elements cannot play: `play()` rejects with NotSupportedError.
- Canvas: no `transferControlToOffscreen`/`captureStream`, video frames draw
  nothing, `premultiplyAlpha`/`colorSpaceConversion` are ignored, and a
  broken image draws nothing instead of throwing.
- `<dialog>` has no top layer or inertness.
