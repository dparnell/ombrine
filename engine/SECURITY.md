# engine — security policy

This file documents the security rules the engine enforces. Each topic
has its own `##` section; add new topics as new sections at the end.

## URL scheme policy (navigations and subresources)

Implemented in `engine/policy.go` (`navigationAllowed`,
`subresourceAllowed`, `openTab`); tests in `engine/policy_test.go`.
`netload` adds its own `file:` check (`Loader.FilePolicy`, default: only
browser-initiated or `file:`-initiated requests) as a second layer.

**Browser-initiated** loads have no initiator document: address bar
(`Page.Navigate`), command line, history traversal and reload. They may
load any supported scheme, including `file:`, `data:`, `view-source:` and
internal pages.

**Page-initiated** loads carry the initiating document's URL: links,
form submissions, `location` / `host.Navigate`, meta refresh, frame `src`
and frame navigations, `target=_blank` / middle-click new tabs, and every
subresource (scripts, module scripts, style sheets, `@import`, images,
fonts, preload-scanner fetches). For `about:blank` / `about:srcdoc` frames
the policy uses the creator document's URL (`docState.policyURL`) for
subresources.

### Navigations started by a page

| Target | Top-level | Frame |
|---|---|---|
| `http:`, `https:` | allowed | allowed |
| `blob:` | allowed | allowed |
| `javascript:` | runs in the target document (as before) | runs in the frame |
| `about:blank` | allowed | allowed |
| `about:srcdoc` | blocked | allowed (`srcdoc` attribute) |
| `about:search` | blocked, except from an internal page (result paging) | blocked |
| other `about:*` (internal pages) | blocked | blocked |
| `data:` | **blocked** (as Chrome: no renderer-initiated top-level data: navigation) | allowed |
| `file:` | only from a `file:` document | only from a `file:` document |
| `view-source:` | blocked | blocked |
| anything else (`chrome:`, `ftp:`, ...) | blocked | blocked |

A blocked navigation is dropped (no error page, no history entry) and a
console error `not allowed ...: <url>` is logged, as in Chrome.

New-tab navigations (`target=_blank`, middle click, `target=_blank` form
GET) are resolved to an absolute URL and checked as top-level navigations
*before* `Config.OnOpenTab` is called: the UI treats the URL like typed
input, so it must never receive a URL the page could not navigate to.

### Subresources loaded by a page

| Scheme | Allowed |
|---|---|
| `http:`, `https:` | yes (mixed content is not blocked yet) |
| `data:` | yes, **including scripts** (Chrome allows `<script src="data:...">`) |
| `blob:` | yes |
| `about:blank` | yes (empty response) |
| `file:` | only from `file:` documents |
| other `about:*`, `view-source:`, `javascript:`, others | no |

`fetch()` / XHR go through `netload` directly; `netload` rejects `file:`
for non-`file:` initiators and every `about:` URL except `about:blank`.
Redirects are only followed to `http(s):` (`netload/http.go`).

### Internal pages

`about:*` other than `about:blank` / `about:srcdoc` are internal pages
(`isInternalPage`): currently `about:search` and `about:error`. They are
created with scripting disabled and an opaque origin (`"null"`), whatever
`Config.ScriptingEnabled` says.

`about:search?q=...` (`engine/search.go`) fetches DuckDuckGo's HTML
endpoint as a browser-initiated request, parses it with our own HTML
parser, and extracts only result titles, snippets, display URLs and
links. Links are resolved, DuckDuckGo `/l/?uddg=` redirects are
unwrapped, and only `http(s):` targets without userinfo are kept. The page
is rendered from a fixed `html/template` template, so every extracted
string is escaped and no fetched markup, attribute, script, style or image
reaches the page.

## Origins, navigation authority and resource provenance

Added for the 2026-12-22 audit fixes (`AUDIT.md`, "Fix status"). It
supersedes the `javascript:` row of the navigation table above:
`javascript:` URLs no longer run in whichever document is current.

### Effective origin

`internal/origin.Origin` is a tuple (scheme, host, port) or an opaque
origin with a unique identity. Serialization (`"null"` for opaque) is
separate from comparison: two opaque origins are same-origin only if they
are the same identity. The zero `Origin` matches nothing (fail closed).
`file:` URLs share one tuple origin that serializes as `"null"` (file
documents may script each other, never web or opaque documents).

Every document gets its effective origin once, at creation
(`Page.newDocIn`, engine/doc.go), and keeps it:

| Document | Effective origin |
|---|---|
| `about:blank`, `about:srcdoc` | the creator's (initiator of the navigation, else the parent), same identity, also when opaque |
| initial `about:blank` of a frame | the parent's |
| browser-initiated top-level `about:blank` | fresh opaque |
| `data:` URL | fresh opaque |
| sandboxed (own or inherited flags) without `allow-same-origin` | fresh opaque (this includes `about:blank` children) |
| failed load (error page), internal pages | fresh opaque |
| everything else | the URL's origin (`blob:` → creator's) |

Sandboxing flags are inherited: a frame inside a sandboxed document is at
least as restricted (`inheritSandbox`), whatever its own attribute says.

The engine passes the origin to webapi (`Window.SetEffectiveOrigin`,
`OriginHost`). webapi uses it, never the document URL, for: WindowProxy /
membrane same-origin checks (keys from `Origin.Key`), `postMessage`
(`"/"` = the caller's origin, an opaque origin matches only itself, a
URL's opaque origin matches nothing), `fetch`/XHR/`sendBeacon` (request
origin; opaque → `Origin: null`, no same-origin shortcut, no credentials in
`same-origin` mode, cross-site for SameSite), Web Storage (opaque →
`SecurityError`; engine storage areas are keyed by `Origin.Key`),
`document.cookie` (opaque → `SecurityError`; cookie-averse documents read
`""`; the site for cookies is cross-site in cross-site frames), blob URL
store (creator origin key), `history.pushState` (HTML "can have its URL
rewritten"; opaque documents may only change the fragment),
`document.domain` (getter `""` for opaque, setter throws: unsupported).

### Navigation authority (engine/navsec.go)

Every page-initiated navigation carries its initiating document
(`navRequest.source`) and goes to the browsing context it targets: a
frame's own `location`, links, forms, meta refresh, `location.reload()`
and `pushState` act on the frame, never on the top-level page. Entry
points: `host.Navigate`/`NavigatePost`/`Reload` (own context),
`webHost.NavigateFrom` (cross-window `location` assignment, carries the
source window), `navigateNamed` (link/form `target`: `_self`, `_parent`,
`_top`, `_blank`, frame names), frame `src`/`srcdoc` (parent as source),
meta refresh.

- `allowedToNavigate(source, target)`: a document may navigate itself and
  its descendants; its top-level page unless it is sandboxed without
  `allow-top-navigation`; other frames only if not sandboxed and an
  ancestor-or-self of the target is same-origin with it ("familiar with",
  also used to resolve frame names).
- `jsURLAllowed`: a `javascript:` URL runs only if the source is same
  origin-domain with the target's active document **when it would run**;
  otherwise it is ignored with a console error. Browser-initiated
  `javascript:` (address bar) still runs. webapi refuses cross-origin
  `javascript:` assignments up front as well (`Window.navigateFrom`).

### Resource provenance (engine/resfetch.go, internal/secfetch)

`internal/secfetch.Fetch` is the policy fetch path: request mode
(no-cors / cors / same-origin), credentials mode (omit / same-origin /
include, decided per redirect hop), response tainting (basic / cors /
opaque), CORS check (`*` is refused with credentials, which also need
`Access-Control-Allow-Credentials: true`), CORS preflight for non-simple
methods/headers with a bounded preflight cache (`Access-Control-Max-Age`,
default 5 s, cap 2 h), redirects followed hop by hop with origin tainting
(a cross-origin redirect from a URL that is cross-origin to the request
origin makes later hops send `Origin: null`), `no-cors` requires redirect
mode `follow`. fetch()/XHR, module scripts and crossorigin elements use it.

- Images: the `crossorigin` state when the load starts selects the mode;
  CORS loads use their own cache entry and fail (error event) when the
  CORS check fails. The entry records `clean` (no-cors: every URL of the
  redirect chain same-origin with the document; CORS: check passed).
  Canvas `drawImage`/`createPattern`/`createImageBitmap` taint from that
  record only (`ImageProvenancer`); a `crossorigin` change starts a new
  load and the old image stays current until it completes (pending
  request), so no attribute change can bless existing bytes.
- Style sheets: `<link crossorigin>` is fetched in CORS mode; CSSOM
  `cssRules` uses the recorded provenance (`SheetProvenancer`).
- Scripts: module scripts (initial external module, static and dynamic
  imports, import-map targets) use CORS mode (credentials same-origin
  unless `crossorigin=use-credentials`) and require a JavaScript MIME type
  in `Content-Type`; failures are errors. Classic scripts are no-cors
  unless `crossorigin` is set; a cross-origin classic script without CORS
  is muted: `window.onerror` gets `"Script error."` with no location or
  error object (also for later errors thrown by its functions). The
  preload scanner skips module and crossorigin scripts/sheets so a no-cors
  preload is never reused for a CORS fetch.
- `createImageBitmap(blob)` decodes only with `imagecodec` (same limits as
  `<img>`: 24 MP, 32768 px per side, 64 MiB input, first frame); blob
  bitmaps are origin-clean (the bytes are script-readable anyway).

Known gaps: module imports always use credentials `same-origin` (the root
script's `use-credentials` is not propagated); module loading is
synchronous on the event loop; blob URLs of opaque origins cannot be used
as `<img>`/`<script>` sources (netload's scheme handler only sees the
initiator URL; fetch/XHR/modules serve them directly); the CSP `sandbox`
directive, `allow-popups`/`allow-forms` sandbox tokens and
`window.open` are not implemented; `Timing-Allow-Origin` is not needed
(no resource timing details are exposed).
