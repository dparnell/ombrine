# netload — status and known gaps

## Security posture (implemented)
- Size caps before buffering: body 50 MiB default (images 32 MiB,
  scripts/styles 16 MiB, per-request override), 256 KiB response headers,
  64 MiB serialized data: URLs, 20 redirects.
- Content-Encoding gzip/x-gzip/deflate (zlib or raw); at most 2 nested
  layers; decompressed output capped by the body limit and aborted when
  > 10 MiB and > 100x the compressed size.
- Timeouts: dial 15s, TLS handshake 15s, response header 30s, idle conn
  90s, whole fetch 60s (Loader.Timeout); context cancellation.
- TLS: stdlib, MinVersion TLS 1.2, verification always on.
- Redirects only to http(s); embedded credentials rejected on subresources
  and never sent; Authorization dropped on cross-origin redirects.
- Referer: policies implemented; https→http never gets a Referer (stricter
  than spec, even for unsafe-url and loopback targets); file:/data:/about:
  referrers never sent.
- Cookies: own CookieJar (public-suffix checks, 4 KiB per cookie, 180 per
  registrable domain, 3000 total with LRU eviction, 400-day max age,
  Secure/HttpOnly/SameSite (Lax by default), __Secure-/__Host- prefixes,
  "leave secure cookies alone"). HttpOnly is recorded; DocumentCookie /
  SetDocumentCookie implement document.cookie semantics for webapi.
- Sniffing bounded: MIME sniffing reads 1445 bytes, meta prescan 1024
  bytes, UTF-8 autodetection 64 KiB.
- HTTP cache is partitioned by (top-level site, frame site), so a
  credentialed first-party response is never served to a cross-site
  context. `Cache.Invalidate(u)` clears every partition.
- SameSite: a request is same-site only if the target, the initiating
  document and the top-level document are all same-site (a cross-site or
  data: frame inside a page is a cross-site context). Callers must pass the
  *document* URL as `Request.Initiator` (the creator's URL for
  about:blank/srcdoc documents, or leave it about:).
- Forbidden methods (CONNECT/TRACE/TRACK) are refused; a Referrer-Policy
  response header on a redirect applies to the following hops.

## Known gaps
- No brotli or zstd decoding (not advertised in Accept-Encoding; a server
  sending them anyway yields ErrUnsupportedEncoding).
- Whole bodies are buffered; no streaming/progress API, no Range requests.
- CORS, mixed-content blocking, CSP, HSTS and Sec-Fetch-* headers are not
  implemented here (CORS checks belong to webapi using Response.Header and
  Request.Credentials; IsForbiddenRequestHeader is provided for filtering
  script-supplied headers).
- HTTP cache: memory only, no stale-while-revalidate, no request
  coalescing of concurrent identical fetches, s-maxage ignored (private
  cache), POST/PUT invalidate only the target URL.
- Cookie jar is not persisted; Partitioned (CHIPS) attribute ignored; no
  2-minute "Lax+POST" exception for default-Lax cookies.
- URL parsing builds on net/url: IPv4 shorthand (http://0x7f.1/) isn't
  normalized, queries are always UTF-8 percent-encoded (no document-charset
  query encoding), "%zz" in paths serializes as "%25zz".
- No HTTP authentication (401 challenges) and no proxy authentication.
- MIME sniffing: feed (RSS/Atom) detection inside "text/html" and MP3
  without ID3 are not implemented.
- about: supports only about:blank (about:srcdoc is the engine's job).
