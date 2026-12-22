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

## Forced dark mode (requests to other packages)

- svg/style.go computes the styles of SVG descendants with
  `Resolver.Engine.Compute` directly, so neither `Resolver.Override`
  (CSS animations) nor the forced dark remap (`Resolver.ForcedDark`)
  reaches inline SVG content; only colours inherited from the HTML parent
  are remapped. Fix: call `st.r.PostCompute(n, cs)` after
  `Engine.Compute` in `styler.compute` (style/dark.go).

## Requests from netload (profile, HSTS, mixed content, br/zstd)

netload now decodes `br`/`zstd`, enforces HSTS and Mixed Content inside
`Loader.Fetch`, and the new `browser/profile` package provides persistent
state. Nothing changes for the engine until it opts in, except that mixed
content is now blocked/upgraded by default (see 4).

1. **Config field** (engine/page.go `Config`): add
   `Profile *profile.Profile` (optional).
   - In `NewPage`: if `cfg.Loader == nil && cfg.Profile != nil`, use
     `cfg.Loader = cfg.Profile.NewLoader()`; if both are set call
     `cfg.Profile.ConfigureLoader(cfg.Loader)` before the first fetch
     (it sets `Jar`, `Cache`, `HSTS`). `nil` keeps today's behaviour
     (`netload.NewLoader()`: memory-only cookies/cache, HSTS preload list).
   - Several pages/tabs share one Profile (all methods goroutine-safe).
2. **localStorage** (engine/host.go:120 `host.Storage`, glue at
   engine/webapi_glue.go:97): when `!session && p.cfg.Profile != nil`, return
   `p.cfg.Profile.LocalStorage(origin)` where `origin` is the serialized
   *effective* origin (today `netload.Origin(h.ds.url)`; use "null" for
   sandboxed/opaque documents). It returns `*profile.Storage` (method set
   = `webapi.Storage`) or **nil for opaque origins — return an untyped nil
   `webapi.Storage`** in that case, not a typed nil pointer.
   sessionStorage stays `memStorage`. Pages of one origin share the same
   `*profile.Storage`, so writes are visible across tabs; cross-window
   `storage` events are not fired (would need a page registry in engine).
3. **History**: in `Page.commit` (engine/nav.go:293), after a successful
   top-level commit (`err == nil`), when `!req.traversal && !req.reload`
   and the scheme is http/https/file:
   `p.cfg.Profile.History().Add(finalURL.String(), "", time.Now())`.
   Where the title is reported (engine/render.go:134, `OnTitle`), for the
   top-level document: `p.cfg.Profile.History().SetTitle(p.urlStr, t)`.
   Both are cheap (one appended journal line) and safe on the event loop.
4. **Mixed Content** is enforced in netload for every request and redirect
   hop, keyed on `Request.Initiator` *and* `Request.TopLevel`: blockable
   requests (script, style, iframe, font, object, fetch/XHR) from an https
   context to http fail with `netload.ErrMixedContent`; images/media are
   transparently upgraded to https (`resp.URL` is the https URL).
   - Please set `TopLevel: <top-level document URL>` on all subresource and
     frame requests (engine/scripts.go:41 and :124, images.go
     `fetchSubWith`, frames.go:295); today only `Initiator` is set, so
     about:blank/srcdoc frames inside https pages escape the check.
   - On `errors.Is(err, netload.ErrMixedContent)` log a console warning
     ("Mixed Content: The page at '<doc>' was loaded over HTTPS, but
     requested an insecure <dest> '<url>'. This request has been blocked.").
   - internal/secfetch: `resp.URL` may differ from the URL it asked for
     (HSTS or mixed-content upgrade to https); use `resp.URL` as the current
     URL for CORS/tainting decisions and for resolving `Location`.
   - webapi WebSocket: check `netload.MixedContentPolicy` (ws: from https
     → Block) and upgrade ws→wss with `loader.HSTS.Upgrade(u)`.
5. **UI / cmd** (ui/browser.go, cmd/browser/main.go — owners please wire):
   - Startup: `prof, err := profile.Open(profile.Options{Dir: *profileDir})`
     (flag `-profile DIR`, default `profile.DefaultDir()`); `-private`
     → `profile.OpenInMemory()`. On `errors.Is(err, profile.ErrLocked)`
     (another instance running) tell the user and fall back to
     `profile.OpenInMemory()`. Add `Profile *profile.Profile` to
     `ui.Config`.
   - ui/browser.go:141 `loader: prof.NewLoader()`; pass `Profile: prof` in
     the `engine.Config` built at ui/browser.go:192.
   - Exit: after closing the tabs at the end of `ui.Run`, call
     `prof.Close()` (flushes debounced cookies/HSTS/localStorage writes and
     releases the lock).
   - Address bar suggestions: `prof.History().Search(text, 8)`;
     bookmarks: `prof.Bookmarks().Add(url, title)` (Ctrl+D), `Find(url)`
     for the star state, `List()`, `RemoveURL(url)`.
   - "Clear browsing data": `prof.History().Clear()`,
     `prof.Cookies().Clear()`, `prof.Cache().Clear()` (memory + disk),
     `prof.HSTS().Clear()` (learned entries; the preload list stays).
   - Headless mode (cmd/browser `runHeadless`) must not open the on-disk
     profile: keep `netload.NewLoader()` or use `profile.OpenInMemory()`.
6. `netload.Response.Proto` ("HTTP/2.0" / "HTTP/1.1") is available for a
   status line or devtools.
