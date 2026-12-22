# engine — known issues in other packages (with repro) and gaps

## Bugs in other packages (worked around)

- layout/overflow.go:192 `Tree.ScrollInfo` returns scrollH == clientH for a
  `position:fixed` scroll container (`overflow:auto`) whose content is taller;
  the same element with `position:absolute` reports the right size. Repro:
  `<div style="position:fixed;top:0;overflow:auto;height:100px"><div style="height:1000px"></div></div>`
  → ScrollInfo = (w, 100, w, 100). Effect: wheel/scrollbar scrolling of
  fixed scroll containers does nothing.
- dom/events.go:380 activation behaviour runs only when `Event.Interface ==
  "MouseEvent"`; per UI Events `click` is a `PointerEvent`. The engine
  dispatches click with Interface "MouseEvent" to get activation.

## Notes for webapi

- Element scroll offsets set by script go straight to the layout tree
  (`webapi/element.go` setElementScroll → `Tree.SetScroll`). The engine
  harvests them from the old tree before every relayout, so they survive;
  an optional host hook (`SetElementScroll(n, x, y)`) would be cleaner.

## Engine gaps

- No iframes (rendered as empty boxes), no bfcache, no downloads.
- Text selection in page content (outside form fields) is not implemented;
  form fields support caret, Shift-selection, double/triple click, and
  clipboard.
- contenteditable editing is not implemented.
- Text fields do not scroll horizontally when the value is wider than the
  field (layout paints the value from the left edge, clipped).
- `<select multiple>` list boxes cannot be changed with the mouse.
- Animated images show their first frame only.
- beforeunload cannot cancel a navigation (no prompt).
- Favicons are not loaded.
