# anim: CSS transitions and animations

`anim.Timeline` runs CSS Transitions and CSS Animations (`@keyframes`) for
one document. Each frame it reads the computed styles from the
`style.Resolver`, starts and cancels transitions and animations, fires
events, and keeps a set of animated values per element. The style resolver
applies those values through a hook, so layout, paint and
`getComputedStyle` all see the animated styles.

## API

```go
tl := anim.New()
tl.OnEvent = func(ev anim.Event) { ... }      // queue a DOM event task

changed := tl.Update(doc, resolver, now)       // once per frame
style   := tl.Apply(n, baseStyle)              // the resolver hook (see below)
tl.Running() bool                              // schedule another frame?
tl.Animated(n) bool                            // n has animated values now
```

- `now` is a `time.Duration` on the document timeline: monotonic time
  since the document was created, the same clock as
  `performance.now()` and `document.timeline.currentTime`. Going
  backwards is ignored.
- `Event{Type, Target, Name, ElapsedTime, PseudoElement}`: `Type` is one of
  `animationstart`, `animationiteration`, `animationend`,
  `animationcancel`, `transitionrun`, `transitionstart`, `transitionend`,
  `transitioncancel`. `Name` is the `animationName` or the `propertyName`;
  `ElapsedTime` is in seconds; `PseudoElement` is always `""`. Events are
  delivered synchronously during `Update`, in the order they happen within
  the frame. The callback must not run script re-entrantly: queue the
  dispatch (they bubble, are not cancelable, and use the
  AnimationEvent/TransitionEvent interfaces).

## What the engine must do each frame

Do this in the "update the rendering" step, after requestAnimationFrame
callbacks and before style, layout and paint:

```go
if ds.anim == nil {
    ds.anim = anim.New()
    ds.anim.OnEvent = func(ev anim.Event) { ds.queueAnimationEvent(ev) }
    ds.resolver.Override = ds.anim.Apply          // requested hook, below
}
if ds.anim.Update(ds.doc, ds.resolver, ds.timelineNow()) {
    ds.resolver.InvalidateStyles()                // requested, below
    ds.needLayout = true                          // relayout and repaint
}
// ... layout, paint ...
if ds.anim.Running() {
    ds.requestFrame()                             // keep animating (~60 Hz)
}
```

Notes:

- `Update` calls `resolver.Style(n)` for every element (display:none
  subtrees are skipped and their animations cancelled), so it must run on
  the thread that owns the resolver.
- When a document is unloaded, drop the timeline. No events are fired.
- Removing an element, or setting `display: none` on it or on an ancestor,
  cancels its animations and transitions (`animationcancel`,
  `transitioncancel`) at the next `Update`.
- While `Running()` is false, nothing changes over time. Call `Update`
  again after the next DOM or style change; a frame triggered by a
  mutation is enough.
- Element hit-testing and scrolling need no changes: they use the layout
  tree built from the animated styles.

## Requested change in `style` (coordinator-owned)

The timeline cannot inject its values without a hook in
`style.Resolver`. Please add this, exactly:

```go
// in type Resolver struct:

    // Override, if set, post-processes every computed element style
    // before it is cached and before descendants inherit from it. It
    // returns cs itself or a modified copy; it must not mutate cs.
    // anim.Timeline.Apply implements it.
    Override func(n *dom.Node, cs *css.ComputedStyle) *css.ComputedStyle
```

In `(*Resolver).style`, inside the loop that computes the chain:

```go
cs := r.Engine.Compute(Element(e), r.inlineDecls(e), parent, css.PseudoNone)
if r.Override != nil {
    if o := r.Override(e, cs); o != nil {
        cs = o
    }
}
r.cache[e] = cs
parent = cs
```

And a cheaper invalidation for animation frames (`Invalidate` also calls
`Engine.Invalidate`, which rebuilds the rule index):

```go
// InvalidateStyles drops the cached computed styles (but keeps the
// stylesheets and the selector index), e.g. after animated values change.
func (r *Resolver) InvalidateStyles() {
    r.cache = map[*dom.Node]*css.ComputedStyle{}
    r.pseudo = map[pseudoKey]*css.ComputedStyle{}
}
```

`PseudoStyle` keeps working: pseudo-element styles inherit from the
overridden element style. Until the hook exists, `Update` still runs and
fires every event, but the animated values are only visible through
`tl.Apply(n, resolver.Style(n))`.

## How it works

- **Base styles.** `Update` records each element's base (un-animated)
  style. When the hook is installed, `resolver.Style(n)` returns the
  overridden style, so `Apply` remembers which base produced it.
- **Transitions** (CSS Transitions 1 §3). A transition starts when an
  element's base style differs from the previous frame's base style for a
  property listed in the new style's `transition-property`. The property
  must be interpolable, or `transition-behavior: allow-discrete` must be
  set, and the combined duration must be positive. The start value is the
  current animated value when a transition was already running on that
  property, otherwise the previous base value. Reversing a running
  transition back to its start value shortens it by the reversing
  shortening factor. A transition is cancelled when its property is
  removed from `transition-property`, or when its target changes with a
  zero duration. Shorthands expand to longhands, and `all` means
  `css.AnimatableProperties()`. Changes of inherited properties are
  ignored while an ancestor animates them, so an animated parent color
  does not start transitions on its children.
- **Animations** (CSS Animations 1). `animation-name` entries are matched
  to running animations by name, so a re-styled element keeps its running
  animations. The other `animation-*` lists repeat cyclically. Supported:
  duration, delay (negative too), iteration count (fractional and
  infinite), direction, fill mode, play state (pausing freezes the local
  time), and the per-keyframe `animation-timing-function`. Implicit
  `from`/`to` keyframes use the base value. Keyframe styles come from
  `css.Engine.ApplyKeyframe` (it handles var(), em and inherit) and are
  cached per base style. Logical properties in keyframes map to physical
  ones by the element's writing mode and direction.
- **Composition.** Animations apply in `animation-name` order, and
  transitions apply on top of them (transitions rank above animations in
  the cascade). Values interpolate with `css.InterpolateProperty`.
  Non-interpolable values flip at 50%, and `visibility` follows the
  special rule.
- **Bounds.** At most 200 000 elements are visited per `Update`, with 32
  animations and 128 transitions per element, 256 keyframes per rule and
  tree depth 4096. There is no recursion. A nil Timeline, document or
  resolver is a no-op.

## Gaps

- Pseudo-elements (`::before`/`::after`) are not animated.
- No Web Animations API (`element.animate`, `getAnimations`); the
  timeline's state is internal.
- `animation-composition`, `animation-timeline` (scroll timelines) and
  `animation-range` are ignored.
- The before-change style for transitions is the previous frame's base
  style. The spec uses the previous style change event, which only
  differs when the style changes several times within one frame.
- Animated values override `!important` declarations. The spec ranks
  important declarations above animations (but below transitions).
