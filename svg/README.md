# svg — SMIL animation and foreignObject integration

This file is the integration contract between `svg` and `engine`, `layout`
and `webapi` for SMIL animation (`<animate>`, `<set>`,
`<animateTransform>`, `<animateMotion>`, legacy `<animateColor>`) and
`<foreignObject>`. Static rendering is documented in the package comments
and ARCHITECTURE.md.

## Model

* `svg.Timeline` holds the timing state of one document: intervals,
  instance times (offsets, syncbase, events, `beginElement`), repeat
  iterations and fill state. It is safe for concurrent use.
* `tl.Update(doc, now)` advances the timeline to clock time `now` and
  builds a snapshot of animated values. **The DOM is never modified.**
  Rendering entry points (`Render`, `HitTest`, `HitTestWith`, `LinkAt`)
  use the snapshot instead of base attribute and property values when the
  resolver they receive has a timeline attached (`svg.AttachTimeline`).
* Clock: `now` is in seconds on any monotonic clock the caller chooses.
  Document time 0 (the SMIL document begin) is the clock time of the first
  `Update`. Pause, seek and `getCurrentTime` are expressed in document time.
* Animated CSS properties (`fill`, `opacity`, ...) apply at the top of the
  author cascade (they beat style rules and the `style` attribute, but not
  `!important`), are inherited by descendants, and compose with CSS
  animations (`style.Resolver.Override` is applied by svg too).
* Animated XML attributes (`x`, `d`, `points`, `viewBox`, `transform`,
  `href`, filter and gradient attributes ...) replace the attribute value
  everywhere the renderer reads it. `animateMotion` adds a supplemental
  transform in the parent's user space (applied after `transform`).

## Engine: per document

```go
tl := svg.NewTimeline()
svg.AttachTimeline(resolver, tl)  // the style.Resolver passed to layout/svg
```

Attach once per document (the registry holds the resolver weakly; it is
dropped with the resolver, or call `svg.AttachTimeline(resolver, nil)`).
Start the timeline at the SVG load event: for HTML documents at
`DOMContentLoaded`/`load`, for standalone SVG documents at `load`
(call `tl.Update(doc, now)` then; documents with no animation elements are
cheap: `svg.HasAnimations(doc)` tells whether frames are ever needed).

## Engine: per frame

Before painting a frame of a document that has a timeline:

```go
changed := tl.Update(doc, now)
for _, ev := range tl.TakeEvents() {
    // dispatch a TimeEvent (non-bubbling, not cancelable) named ev.Type
    // ("beginEvent", "endEvent", "repeatEvent"; detail = ev.Detail) at
    // ev.Target, the animation element
}
if changed {
    if tl.AffectsLayout() { /* an <svg>'s width/height/viewBox is animated: relayout */ }
    // repaint the document (inline <svg> boxes; or the whole viewport)
}
next, ok := tl.NextUpdate(now) // schedule the next frame at `next`; !ok: idle
                               // until an event, a DOM call or a DOM change
```

* `Update` re-scans the document for animation elements whenever
  `doc.Version` changed (inserted/removed animations, edited attributes),
  so script changes are picked up automatically.
* While `tl.Active()` is true and the timeline is not paused, animate at
  display rate (NextUpdate returns `now`).

## Engine: events

For every DOM event dispatched in the document, after dispatch:

```go
tl.Trigger(target, ev.Type, now)   // target = the event target node
```

`Trigger` resolves event-based `begin`/`end` conditions (`begin="click"`,
`begin="btn.mouseover+1s"`) on the target and, for bubbling event types,
its ancestors (call it once per event, not per path node). Key presses also
call `tl.TriggerAccessKey(key, now)` (for `accessKey(x)` conditions). SVG
1.1 names (`activate`, `DOMFocusIn`, `focusin`) are mapped to `click`,
`focusin`, `focusout`.

## Engine/layout: SVG as image (`<img src=anim.svg>`, CSS images)

Either

* call `svg.RenderDocumentAt(doc, w, h, res, t)` with `t` = seconds since
  the image's timeline started (its load), or
* keep calling `svg.RenderDocument` and implement on the provider passed to
  it the optional interface

  ```go
  type DocumentClock interface {
      SVGDocumentTime(doc *dom.Document) (t float64, ok bool)
  }
  ```

  so layout's existing `RenderSVGDocument` hook animates without changes.

Repaint such images while `svg.HasAnimations(doc)` (cache the result per
document) at display rate. Repeated calls for one document reuse a cached
timeline (16 documents, LRU), so increasing `t` is incremental; going
back in time replays from 0. Nested `<image href=x.svg>` and `feImage`
documents animate with the host's time. Images never receive events.

## webapi: SVGAnimationElement

The engine exposes the document's timeline to webapi (see
webapi/TODO.md "Requests from svg"). `now` is the engine clock used for
`Update`; the effects show at the next `Update`.

| JS | Go |
|---|---|
| `anim.beginElement()` | `tl.BeginElement(el, now)` (error → none: per spec it always returns undefined) |
| `anim.beginElementAt(offset)` | `tl.BeginElementAt(el, offset, now)` |
| `anim.endElement()` | `tl.EndElement(el, now)` |
| `anim.endElementAt(offset)` | `tl.EndElementAt(el, offset, now)` |
| `anim.getStartTime()` | `t, ok := tl.StartTime(el)`; `!ok` → throw `InvalidStateError` |
| `anim.getCurrentTime()` | `tl.CurrentTime(now)` |
| `anim.getSimpleDuration()` | `d, ok := tl.SimpleDuration(el)`; `!ok` → throw `NotSupportedError` |
| `anim.targetElement` | href target or parent element (webapi can compute it) |
| `onbegin` / `onend` / `onrepeat` | event handler attributes for the events from `TakeEvents` |

`BeginElement`/`EndElement` return `svg.ErrNotAnimation` for elements that
are not animation elements of the document (or are disabled, e.g. missing
`attributeName`); JS methods ignore it.

## webapi: SVGSVGElement

| JS | Go |
|---|---|
| `svg.pauseAnimations()` | `tl.Pause(now)` |
| `svg.unpauseAnimations()` | `tl.Unpause(now)` |
| `svg.animationsPaused()` | `tl.Paused()` |
| `svg.getCurrentTime()` | `tl.CurrentTime(now)` |
| `svg.setCurrentTime(t)` | `tl.SetCurrentTime(t, now)` (negative → 0, non-finite ignored; seeking backwards replays and discards event/beginElement times) |

The timeline is per document, so every `<svg>` element of a document
controls the same timeline (as in browsers for inline SVG).

`SVGAnimatedXxx.animVal` can be served by
`tl.AnimatedValue(el, attrName, baseValue) (string, bool)`.

## foreignObject

`svg` cannot import `layout`, so it calls two hook variables the engine
wires to layout (see layout/TODO.md and engine/TODO.md "Requests from svg"):

```go
svg.RenderForeignObject  func(c *gfx.Canvas, fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect)
svg.HitTestForeignObject func(fo *dom.Node, r *style.Resolver, res resource.Provider, box geom.Rect, p geom.Point) *dom.Node
```

* `box` is the foreignObject rectangle (x, y, width, height) in its user
  space. When `RenderForeignObject` runs, the canvas transform maps that
  user space to device pixels and the overflow clip (UA `overflow: hidden`)
  is set. Group effects (opacity, filter, clip-path, mask, transform) of
  the foreignObject are applied by svg around the call.
* `HitTestForeignObject` receives `p` in the same user space.
* With the hooks unset, foreignObject paints nothing and hit tests return
  the foreignObject element; `requiredExtensions="http://www.w3.org/1999/xhtml"`
  is true only when `RenderForeignObject` is set.

## Limits

`MaxAnimations` (4096 per document), `MaxAnimChainDepth` (32, propagation
depth of syncbase/event dependencies), `MaxAnimSteps` (interval
transitions per Update; long seeks over fast loops continue on later
Updates), `MaxInstanceTimes` (256 per begin/end list),
`MaxPendingEvents`. Syncbase cycles are detected (Tarjan SCC); inside a
cycle only instance times moving forward in time are accepted, so legal
loops (`begin="0; b.end"` / `begin="a.end"`) run and regressing cycles
(`begin="b.begin-1s"` ↔ `begin="a.begin"`) terminate. `tl.Overloaded()`
reports that a limit was hit.
