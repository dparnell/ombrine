# webapi TODO

## Bugs and API gaps found in other packages (worked around in webapi)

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
8. **dom: date/time sanitization and `email multiple` are missing**
   (`dom/forms.go`). Range min/max/step is done in dom now.
9. **canvas: `Encode` accepts `image/jpg` as JPEG** (browsers fall back to
   PNG).
10. **js: no native constructors in the Go API.** `rt.NewFunction` makes
    non-constructible functions, and `Class` is the only way to get a
    constructor. The cross-window membrane (`frames.go`) proxies functions
    with NewFunction, so `new otherWindow.CustomEvent(...)` throws "is not
    a constructor". Same-origin access to other windows' plain functions,
    objects and DOM works. A `rt.NewConstructor(name, length, fn func(rt,
    newTarget, args))` would fix it.

## Requests for the engine

- Provide the canvas bitmap to the layout resource provider through
  `Window.CanvasBitmap` (webapitest does so via `SetCanvasSource`).

## Known gaps in webapi

- No `storage` event, no BroadcastChannel, no MessageChannel or workers.
  `postMessage` works to self, to frames, and to parent/top.
- `customElements` is a registry only: no upgrades, lifecycle callbacks or
  `is=`.
- Selection: a single range (dom.Selection). The engine renders it and
  copies it. `Selection.modify` is a no-op, `execCommand` and `designMode`
  are stubs, and selections inside text controls are not reflected in
  `getSelection()`.
- Frames: WindowProxy objects for other windows are per-runtime proxies.
  Same-origin access goes through a membrane (frames.go): functions and
  objects are forwarded, DOM nodes are wrapped by the accessing window, and
  identity holds per accessing window only (`frames[0].Object !==
  Object`, as in browsers). Cross-origin access allows only the
  cross-origin properties. Exceptions are copied as values. `window.open`
  and `opener` are not supported. `storage` events still don't cross
  windows.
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
  nothing, and `premultiplyAlpha`/`colorSpaceConversion` are ignored.
- `<dialog>` has no top layer or inertness.
