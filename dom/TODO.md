# dom — known gaps and cross-package notes

## Cross-package needs
- **css adapter**: `dom.ElementAdapter` has the method set of `css.Element`, but
  Go has no covariant return types: its navigation methods return
  `*dom.ElementAdapter`, not `css.Element`, and `State` takes
  `dom.ElementState`. Glue code (engine/layout) needs a small wrapper, e.g.
  `type cssEl struct{ a *dom.ElementAdapter }` whose `Parent()` returns
  `css.Element`. It should map css state constants with `dom.StateByName(name)`.
  `Node.Adapter()` caches one adapter per element.
- **querySelector**: `dom.CompileSelector` (a `func(sel string, scope *Node) (Selector, error)`
  variable) has to be set by engine/webapi, wrapping `css.ParseSelector` and
  the adapter above. Until it is set, `QuerySelector`/`QuerySelectorAll`/
  `Matches`/`Closest` return a `NotSupportedError` DOMException.
- **Window**: `Document.Window` (an `EventTarget`) is the top of the event
  path. webapi should set it. `Document.ActivationHook` receives click
  activation for links, submit buttons, and labels. webapi/engine has to
  implement navigation, form submission, and label forwarding there.
- The HTML parser stores the form owner pointer in `UserData("formOwner")`.
  `FormOwner()` uses it when there is no `form` attribute.

## Not implemented / simplified
- Shadow DOM (no ShadowRoot, slots, or retargeting; `composed` is ignored),
  custom elements (`:defined` is always true), and declarative shadow roots.
- MutationObserver queuing semantics (microtasks, subtree/attributeFilter
  options). `AddObserver` delivers records synchronously, and webapi has to
  buffer and filter them. Records are only built when an observer exists.
- Live `HTMLCollection`s are snapshot-cached by `Document.Version`. Every
  mutation, including attribute changes, invalidates all collections.
- Range: Ranges work within one document. Ranges whose boundary points move
  across documents through adopt are not updated. Recursion in
  Extract/CloneContents is capped at depth 4096: deeper partially-contained
  subtrees are truncated.
- Selection (`Document.Selection()`) holds at most one range, as in
  browsers. Selection painting and mouse selection are in the engine.
- NodeIterator/TreeWalker are complete, but filter exceptions are only
  propagated as Go errors.
- `HasClass` in quirks mode uses an ASCII case-insensitive comparison, as
  the spec does.
- Form controls: validity (`:valid`/`:invalid`) only checks `required` and
  value emptiness. There is no constraint validation API, and no
  `input type=file`/color/date value sanitization beyond the basics.
- Focus: `IsFocusable` approximates the spec (tabindex, links, form
  controls, contenteditable, summary). There is no sequential navigation order.
- `Lang()` doesn't consult the HTTP Content-Language header or `<meta http-equiv>`.
- XML documents: `NewXMLDocument` exists, but there is no XML parser or serializer.
- Pre-insertion validity walks ancestors (O(depth)), as the spec does. It
  has a fast path for inserting leaf nodes.
