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
7. (done) Shadow DOM and custom elements are implemented (shadow.go,
   customelements.go).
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
- Custom elements: no scoped registries (`new CustomElementRegistry()`),
  no `connectedMoveCallback`/`moveBefore`, no `formStateRestoreCallback`
  (no session history restore) and no `formDisabledCallback` (disabled
  state changes are not observed). ElementInternals ARIA properties are
  stored but not exposed to accessibility. Elements created in other
  documents (DOMParser, `document.implementation`) are never upgraded,
  as in the spec without a browsing context. `window.event` is always
  undefined.
- ShadowRoot has no `onslotchange` handler property (use addEventListener)
  and no `fullscreenElement`/`pointerLockElement`.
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

## Requests from svg

SMIL animation DOM APIs (contract: svg/README.md). Detect an optional host
extension (the engine implements it, engine/TODO.md "Requests from svg"):

```go
type SVGTimelineHost interface {
    SVGTimeline() (tl *svg.Timeline, now float64) // tl nil: no timeline
}
```

* `SVGAnimationElement` (interfaces `SVGAnimateElement`, `SVGSetElement`,
  `SVGAnimateTransformElement`, `SVGAnimateMotionElement`, `SVGMPathElement`
  for `<mpath>`; wrap.go has no entries for them yet):
  `beginElement()` → `tl.BeginElement(el, now)`, `beginElementAt(o)` →
  `tl.BeginElementAt(el, o, now)`, `endElement()` / `endElementAt(o)` →
  `tl.EndElement*`, all returning undefined (ignore errors);
  `getStartTime()` → `tl.StartTime(el)`, throw `InvalidStateError` when
  `!ok`; `getCurrentTime()` → `tl.CurrentTime(now)`;
  `getSimpleDuration()` → `tl.SimpleDuration(el)`, throw
  `NotSupportedError` when `!ok`; `targetElement` (href target or parent);
  `onbegin`/`onend`/`onrepeat` event handler IDL attributes.
* `SVGSVGElement`: replace the stubs at webapi/element.go:482 with
  `pauseAnimations()` → `tl.Pause(now)`, `unpauseAnimations()` →
  `tl.Unpause(now)`, `animationsPaused()` → `tl.Paused()`,
  `getCurrentTime()` → `tl.CurrentTime(now)`, `setCurrentTime(t)` →
  `tl.SetCurrentTime(t, now)`.
* `TimeEvent` interface (`view`, `detail`, `initTimeEvent`) for the
  beginEvent/endEvent/repeatEvent the engine dispatches.
* `SVGAnimatedLength/Number/String/Transform….animVal`: may use
  `tl.AnimatedValue(el, attr, baseVal) (string, bool)`.
* `getBBox()`, `getCTM()` etc. currently ignore animation (svg.BBox has no
  resources); fine for now.

## Oracle findings

Found by the differential harness against headless Chromium
(`go run ./cmd/oracle -filter <case>`, cases in `testdata/oracle/`, marked
`known_failure`; remove the marker when fixed — the run reports XPASS).

- **css/getcomputedstyle-null-pseudo** — `getComputedStyle(el, null)`
  (the classic jQuery form) returns an empty declaration: expected
  `["rgb(1, 2, 3)","4px"]` for `.color` / `getPropertyValue('margin-left')`,
  actual `["",""]`. cssom.go: `c.StrOr(1, "")` turns null into "null",
  `parsePseudo` fails → `PseudoUnsupported`. null/undefined must mean no
  pseudo-element.
- **css/used-values** — `#p{width:400px}#a{margin-left:10%;padding:5%}`:
  expected margin-left `40px`, padding-top `20px`, width `320px`, height
  `0px`; actual `10%`, `5%`, `360px`, `40px`. Percentage margins/padding
  (and insets) need used-value resolution; `usedValue` then fails to
  subtract the padding because `ParseFloat("5%")` is 0.
- **css/flex-grid-computed** — `grid-template-columns:repeat(2,50px)` on a
  grid container: expected resolved value `50px 50px`, actual
  `repeat(2, 50px)` (for grid containers the resolved value is the used
  track list; same for grid-template-rows).
- **dom/inner-text** — `<div style="text-transform:uppercase">up</div>`
  inside the element: innerText expected `...\nUP`, actual `...\nup`
  (innerText applies text-transform).
