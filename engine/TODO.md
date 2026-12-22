# engine — known issues in other packages (with repro) and gaps

## Bugs in other packages (worked around)

- layout/overflow.go:192 `Tree.ScrollInfo` returns scrollH == clientH for a
  `position:fixed` scroll container (`overflow:auto`) whose content is taller;
  the same element with `position:absolute` reports the right size. Repro:
  `<div style="position:fixed;top:0;overflow:auto;height:100px"><div style="height:1000px"></div></div>`
  → ScrollInfo = (w, 100, w, 100). Effect: wheel/scrollbar scrolling of
  fixed scroll containers does nothing.
- layout paints `<iframe>` as a white box and does not call
  `resource.FrameProvider` yet (layout/TODO.md "Requests from
  integration" 1). The engine paints frame documents as an overlay after
  `Tree.Paint`, so they are drawn above content that should cover them.

## Engine gaps

- Frames: no `<frameset>` layout, `sandbox` handles scripts, origin
  (`allow-same-origin`) and nothing else (forms, popups, top navigation
  are not restricted). Frame navigations add no session history entries.
  `loading=lazy` is ignored. Cross-window `new otherWindow.Ctor()` does not
  work (see webapi/TODO.md).
- Animated images are fully decoded up front within a pixel budget
  (40M px per image, 100M px per document); larger animations show their
  first frame only. CSS background animations repaint the whole viewport.
- Selection: no keyboard selection in page content (Shift+arrows), no
  drag-and-drop of selected text, and triple-click selects the nearest
  block-level ancestor by tag name, not by computed display.
- No bfcache, no downloads.
- contenteditable editing is not implemented.
- Text fields do not scroll horizontally when the value is wider than the
  field (layout paints the value from the left edge, clipped).
- `<select multiple>` list boxes cannot be changed with the mouse.
- beforeunload cannot cancel a navigation (no prompt).
- Favicons are not loaded.
