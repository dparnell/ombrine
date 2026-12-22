package engine

// Regression tests for the 2026-12-22 security audit fixes (AUDIT.md,
// "Fix status"): navigation entry points and javascript: URL authority,
// effective origins (inherited, opaque, sandboxed), storage, CORS-mode
// images/modules/style sheets, muted errors and image provenance across
// redirects and attribute mutations. Probes of the audit itself are in
// security_audit_test.go.

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// secRoute is a canned response; "{A}", "{B}" in body and header values
// are replaced by the two sites' URLs.
type secRoute struct {
	ct     string // default text/html
	body   string
	hdr    map[string]string
	status int
	png    bool // serve a 1x1 PNG with pixel (23,45,67)
}

// secSites are two loopback servers (two origins) serving routes keyed
// "A/path" and "B/path"; requests are recorded as "A GET /path origin=..".
type secSites struct {
	A, B *httptest.Server
	mu   sync.Mutex
	reqs []string
}

func newSecSites(t *testing.T, routes map[string]secRoute) *secSites {
	t.Helper()
	s := &secSites{}
	handler := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			s.reqs = append(s.reqs, name+" "+r.Method+" "+r.URL.Path+" origin="+r.Header.Get("Origin"))
			s.mu.Unlock()
			rt, ok := routes[name+r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			sub := strings.NewReplacer("{A}", s.A.URL, "{B}", s.B.URL)
			for k, v := range rt.hdr {
				w.Header().Set(k, sub.Replace(v))
			}
			if rt.png {
				w.Header().Set("Content-Type", "image/png")
				img := image.NewRGBA(image.Rect(0, 0, 1, 1))
				img.SetRGBA(0, 0, color.RGBA{R: 23, G: 45, B: 67, A: 255})
				png.Encode(w, img)
				return
			}
			ct := rt.ct
			if ct == "" {
				ct = "text/html"
			}
			w.Header().Set("Content-Type", ct)
			if rt.status != 0 {
				w.WriteHeader(rt.status)
			}
			fmt.Fprint(w, sub.Replace(rt.body))
		}
	}
	s.A = httptest.NewServer(handler("A"))
	s.B = httptest.NewServer(handler("B"))
	t.Cleanup(s.A.Close)
	t.Cleanup(s.B.Close)
	return s
}

func (s *secSites) requested(prefix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.reqs {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

// waitLog waits (bounded) for a console log line starting with prefix.
func waitLog(tp *testPage, prefix string) bool { return auditObserved(tp, prefix) }

// settle lets posted navigations and tasks run.
func settle(tp *testPage) {
	time.Sleep(150 * time.Millisecond)
	tp.idle()
}

// noLog asserts that no log line starting with prefix appeared.
func noLog(t *testing.T, tp *testPage, prefix, what string) {
	t.Helper()
	if l := tp.logs.get("log " + prefix); len(l) > 0 {
		t.Errorf("%s: %v", what, l)
	}
}

const jsMark = "javascript:console.log('PWNED:'+location.origin)"

// TestJavascriptNavigationEntryPoints covers every way a cross-origin
// document can ask another browsing context to run a javascript: URL.
func TestJavascriptNavigationEntryPoints(t *testing.T) {
	cases := []struct {
		name  string
		child string // script/markup of the cross-origin child (origin B) of an A page
	}{
		{"location.assign", `<script>parent.location.assign("` + jsMark + `")</script>`},
		{"location.replace", `<script>parent.location.replace("` + jsMark + `")</script>`},
		{"WindowProxy location setter", `<script>parent.location = "` + jsMark + `"</script>`},
		{"top.location.href", `<script>top.location.href = "` + jsMark + `"</script>`},
		{"link target=_top", `<a id=l target=_top href="` + jsMark + `">x</a><script>document.getElementById('l').click()</script>`},
		{"link target=_parent", `<a id=l target=_parent href="` + jsMark + `">x</a><script>document.getElementById('l').click()</script>`},
		{"named sibling frame", `<a id=l target=victim href="` + jsMark + `">x</a><script>setTimeout(function(){document.getElementById('l').click()},50)</script>`},
		{"form target=_top", `<form id=f target=_top action="` + jsMark + `"></form><script>document.getElementById('f').submit()</script>`},
		{"sibling frame location", `<script>setTimeout(function(){ parent.frames[1].location.href = "` + jsMark + `" },50)</script>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSecSites(t, map[string]secRoute{
				"A/":       {body: `<iframe src="{B}/child"></iframe><iframe name=victim src="/victim"></iframe><script>console.log('PARENT_READY')</script>`},
				"A/victim": {body: `<script>console.log('VICTIM_READY')</script>`},
				"B/child":  {body: `<script>console.log('CHILD_READY')</script>` + c.child},
			})
			tp := newWebPage(t)
			tp.load(s.A.URL + "/")
			if !waitLog(tp, "CHILD_READY") || !waitLog(tp, "VICTIM_READY") {
				t.Fatalf("fixture did not run: %v", tp.logs.get(""))
			}
			settle(tp)
			for _, l := range tp.logs.get("log PWNED:") {
				if l == s.A.URL {
					t.Errorf("cross-origin javascript: URL ran in origin A: %v", tp.logs.get(""))
				}
			}
		})
	}
}

// Positive controls: javascript: URLs from the same origin still run, in
// the right browsing context.
func TestJavascriptNavigationSameOrigin(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/":      {body: `<iframe id=f src="/child"></iframe><iframe id=g></iframe><script>onload=function(){ document.getElementById('g').src = "javascript:console.log('SRC_JS:'+parent.location.origin)" }</script>`},
		"A/child": {body: `<script>parent.location.href = "javascript:console.log('PARENT_JS:'+location.pathname)"</script><a id=l href="javascript:console.log('FRAME_LINK:'+location.pathname)">x</a><script>document.getElementById('l').click()</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	for _, want := range []string{"PARENT_JS:/", "FRAME_LINK:/child", "SRC_JS:" + s.A.URL} {
		if !waitLog(tp, want) {
			t.Errorf("missing %q: %v", want, tp.logs.get(""))
		}
	}
}

// A frame's own navigations (location, links, forms, meta refresh,
// reload, pushState) navigate the frame, never the top-level page.
func TestFrameNavigationRouting(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/":        {body: `<iframe id=f src="/c1"></iframe>`},
		"A/c1":      {body: `<script>history.pushState(null, '', '/pushed'); console.log('PUSHED:'+location.pathname); location.href = '/c2'</script>`},
		"A/c2":      {body: `<a id=l href="/c3">x</a><script>document.getElementById('l').click()</script>`},
		"A/c3":      {body: `<form id=f action="/c4"><input name=q value=1></form><script>document.getElementById('f').submit()</script>`},
		"A/c4":      {body: `<meta http-equiv=refresh content="0; url=/c5">`},
		"A/c5":      {body: `<script>console.log('C5:'+location.pathname+':'+(parent!==window))</script>`},
		"A/escaped": {body: `<script>console.log('TOP_NAVIGATED')</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	if !waitLog(tp, "C5:/c5:true") {
		t.Fatalf("frame navigation chain did not stay in the frame: %v", tp.logs.get(""))
	}
	if !tp.logs.has("log PUSHED:/pushed") {
		t.Errorf("pushState in frame: %v", tp.logs.get(""))
	}
	if u := tp.url(); u != s.A.URL+"/" {
		t.Errorf("top-level URL changed to %s", u)
	}
}

// Sandboxed frames may not navigate their top-level page without
// allow-top-navigation; ordinary cross-origin frames may (framebusting),
// but only with URLs, never javascript:.
func TestSandboxTopNavigation(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/sb":     {body: `<iframe sandbox="allow-scripts" src="/child"></iframe>`},
		"A/sbtop":  {body: `<iframe sandbox="allow-scripts allow-top-navigation" src="/child"></iframe>`},
		"A/child":  {body: `<script>console.log('CHILD:'+origin); top.location.href = '/landed'</script>`},
		"A/landed": {body: `<script>console.log('LANDED')</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/sb")
	if !waitLog(tp, "CHILD:null") {
		t.Fatalf("sandboxed child did not run: %v", tp.logs.get(""))
	}
	settle(tp)
	if tp.logs.has("log LANDED") || tp.url() != s.A.URL+"/sb" {
		t.Errorf("sandboxed frame navigated the top-level page")
	}
	tp.load(s.A.URL + "/sbtop")
	if !waitLog(tp, "LANDED") {
		t.Errorf("allow-top-navigation frame could not navigate top: %v", tp.logs.get(""))
	}
}

// Effective origins: about:blank and srcdoc inherit their creator's
// origin (also an opaque one, by identity), data: and sandboxed documents
// are opaque and distinct, nested frames inherit sandboxing.
func TestInheritedAndOpaqueOrigins(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/": {body: `<iframe id=blank></iframe><iframe id=sd srcdoc="<p id=p>s</p>"></iframe>
<iframe src="data:text/html,%3Ciframe id=i%3E%3C/iframe%3E%3Cscript%3Econsole.log('DATAINNER:'+(document.getElementById('i').contentDocument?'same':'null')+':'+origin)%3C/script%3E"></iframe>
<iframe id=sb sandbox="allow-scripts" src="/sbchild"></iframe>
<script>
localStorage.setItem('k', 'A');
onload = function(){
  var b = document.getElementById('blank');
  b.contentWindow.secret = 'S';
  console.log('BLANK:' + b.contentWindow.origin + ':' + b.contentDocument.body.nodeName + ':' + b.contentWindow.localStorage.getItem('k'));
  console.log('SRCDOC:' + document.getElementById('sd').contentDocument.getElementById('p').textContent + ':' + document.getElementById('sd').contentWindow.origin);
  try { document.getElementById('sb').contentWindow.document; console.log('SB_ACCESS') } catch (e) { console.log('SB_BLOCKED:' + e.name) }
};
</script>`},
		// inside the sandboxed (opaque) document: nested frames inherit
		// the sandboxing flags, so an about:blank child gets a fresh
		// opaque origin (HTML "determine the origin": sandboxed origin
		// flag) and a nested URL frame stays sandboxed even without its
		// own sandbox attribute
		"A/sbchild": {body: `<iframe id=inner></iframe><iframe id=nested src="/nested"></iframe><script>
var d = document.getElementById('inner').contentDocument;
console.log('INNER:' + (d ? 'same' : 'null'));
try { console.log('SBTOP:' + parent.document.title) } catch (e) { console.log('SBTOP_BLOCKED:' + e.name) }
</script>`},
		"A/nested": {body: `<script>console.log('NESTED:' + origin); try { localStorage.length; console.log('NESTED_STORAGE') } catch (e) { console.log('NESTED_STORAGE_DENIED:' + e.name) }</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	want := []string{
		"BLANK:" + s.A.URL + ":BODY:A",
		"SRCDOC:s:" + s.A.URL,
		"SB_BLOCKED:SecurityError",
		"INNER:null",
		"DATAINNER:same:null", // about:blank inherits the data: document's opaque origin
		"SBTOP_BLOCKED:SecurityError",
		"NESTED:null",
		"NESTED_STORAGE_DENIED:SecurityError",
	}
	for _, w := range want {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	for _, l := range tp.logs.get("log NESTED_STORAGE") {
		if !strings.HasPrefix(l, "_DENIED") {
			t.Errorf("nested sandboxed frame got storage: %s", l)
		}
	}
}

// postMessage targetOrigin with opaque origins: "/" from an opaque
// document matches only itself, a tuple targetOrigin never matches an
// opaque target, "*" always matches.
func TestPostMessageOpaqueTargets(t *testing.T) {
	data := "data:text/html," + url.PathEscape(`<script>
onmessage = function(e){ console.log('DATA_GOT:' + e.data + ':' + e.origin) };
parent.postMessage('slash', '/');
parent.postMessage('star', '*');
</script>`)
	s := newSecSites(t, map[string]secRoute{
		"A/": {body: `<iframe id=f src="` + data + `"></iframe><script>
onmessage = function(e){ console.log('TOP_GOT:' + e.data + ':' + e.origin) };
document.getElementById('f').onload = function(){
  var w = document.getElementById('f').contentWindow;
  w.postMessage('to-own-origin', location.origin);
  w.postMessage('to-star', '*');
};
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	if !waitLog(tp, "TOP_GOT:star:null") || !waitLog(tp, "DATA_GOT:to-star:"+s.A.URL) {
		t.Fatalf("'*' messages not delivered: %v", tp.logs.get(""))
	}
	settle(tp)
	noLog(t, tp, "TOP_GOT:slash", "'/' from an opaque document reached another origin")
	noLog(t, tp, "DATA_GOT:to-own-origin", "a tuple targetOrigin matched an opaque document")
}

// Image provenance: same-origin redirect to a cross-origin image taints;
// crossorigin images pass only with a successful CORS check; a failed
// CORS image does not load; patterns and ImageBitmaps inherit taint.
func TestCanvasImageProvenance(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/redir.png": {status: http.StatusFound, hdr: map[string]string{"Location": "{B}/plain.png"}},
		"A/same.png":  {png: true},
		"B/plain.png": {png: true},
		"B/cors.png":  {png: true, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"A/": {body: `<script>
function probe(name, src, co, after) {
  var im = new Image();
  if (co) im.crossOrigin = co;
  im.onload = function(){
    var c = document.createElement('canvas'); c.width = c.height = 1;
    var x = c.getContext('2d'); x.drawImage(im, 0, 0);
    try { console.log(name + ':' + x.getImageData(0,0,1,1).data[0]) } catch (e) { console.log(name + ':' + e.name) }
    if (after) after(im);
  };
  im.onerror = function(){ console.log(name + ':error') };
  im.src = src;
}
probe('SAME', '/same.png');
probe('REDIR', '/redir.png');
probe('PLAIN', '{B}/plain.png', null, function(im){
  var c = document.createElement('canvas'), x = c.getContext('2d');
  x.fillStyle = x.createPattern(im, 'repeat'); x.fillRect(0, 0, 4, 4);
  try { x.getImageData(0,0,1,1); console.log('PATTERN:clean') } catch (e) { console.log('PATTERN:' + e.name) }
  createImageBitmap(im).then(function(b){
    var y = document.createElement('canvas').getContext('2d'); y.drawImage(b, 0, 0);
    try { y.getImageData(0,0,1,1); console.log('BITMAP:clean') } catch (e) { console.log('BITMAP:' + e.name) }
  });
  var t = document.createElement('canvas'); t.width = t.height = 1; var tx = t.getContext('2d'); tx.drawImage(im, 0, 0);
  var u = document.createElement('canvas').getContext('2d'); u.drawImage(t, 0, 0);
  try { u.getImageData(0,0,1,1); console.log('CANVAS2CANVAS:clean') } catch (e) { console.log('CANVAS2CANVAS:' + e.name) }
});
probe('CORS', '{B}/cors.png', 'anonymous');
probe('CORSFAIL', '{B}/plain.png', 'anonymous');
probe('CORSCRED', '{B}/cors.png', 'use-credentials');
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	want := []string{"SAME:23", "REDIR:SecurityError", "PLAIN:SecurityError", "PATTERN:SecurityError",
		"BITMAP:SecurityError", "CANVAS2CANVAS:SecurityError", "CORS:23", "CORSFAIL:error", "CORSCRED:error"}
	for _, w := range want {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	if !s.requested("B GET /cors.png origin=" + s.A.URL) {
		t.Errorf("crossorigin image request without Origin header")
	}
}

// Removing/adding crossorigin while a CORS-approved image is current, and
// switching back, never yields clean pixels from a no-cors response.
func TestCanvasCrossOriginAttributeToggle(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"B/cors.png": {png: true, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"A/": {body: `<script>
function read(im) {
  var c = document.createElement('canvas'); c.width = c.height = 1;
  var x = c.getContext('2d'); x.drawImage(im, 0, 0);
  try { return '' + x.getImageData(0,0,1,1).data[0] } catch (e) { return e.name }
}
var im = new Image(); im.crossOrigin = 'anonymous';
var step = 0;
im.onload = function(){
  step++;
  console.log('STEP' + step + ':' + read(im));
  if (step == 1) { im.removeAttribute('crossorigin'); console.log('AFTER_REMOVE:' + read(im)) }
};
im.src = '{B}/cors.png';
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	if !waitLog(tp, "STEP1:23") {
		t.Fatalf("CORS image: %v", tp.logs.get(""))
	}
	// while the no-cors reload is pending the CORS-approved image stays
	// current (still clean); once it completes, the image is tainted
	if !waitLog(tp, "STEP2:SecurityError") {
		t.Errorf("no-cors reload after removing crossorigin: %v", tp.logs.get("log "))
	}
}

// Module scripts: CORS for the initial external module, static and
// dynamic imports and import-map targets; strict MIME type checking.
func TestModuleScriptCORS(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"B/nocors.js": {ct: "text/javascript", body: `console.log('NOCORS_RAN'); export const v = 1;`},
		"B/cors.js":   {ct: "text/javascript", body: `export const v = 'CORS_OK';`, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"B/text.js":   {ct: "text/plain", body: `console.log('TEXT_RAN'); export const v = 1;`, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"A/plain.js":  {ct: "text/plain", body: `console.log('SAME_TEXT_RAN')`},
		"A/": {body: `<script type="importmap">{"imports": {"lib": "{B}/nocors.js"}}</script>
<script type="module" src="{B}/nocors.js"></script>
<script type="module" src="/plain.js"></script>
<script type="module">import {v} from '{B}/cors.js'; console.log('STATIC:' + v);</script>
<script type="module">import('{B}/nocors.js').then(function(){ console.log('DYNAMIC_OK') }, function(e){ console.log('DYNAMIC:' + e.name) });</script>
<script type="module">import('lib').then(function(){ console.log('MAP_OK') }, function(e){ console.log('MAP:' + e.name) });</script>
<script type="module">import('{B}/text.js').then(function(){ console.log('MIME_OK') }, function(e){ console.log('MIME:' + e.name) });</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	for _, w := range []string{"STATIC:CORS_OK", "DYNAMIC:TypeError", "MAP:TypeError", "MIME:TypeError"} {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	settle(tp)
	for _, bad := range []string{"NOCORS_RAN", "TEXT_RAN", "SAME_TEXT_RAN", "DYNAMIC_OK", "MAP_OK", "MIME_OK"} {
		noLog(t, tp, bad, "module loaded despite CORS/MIME failure")
	}
	if !s.requested("B GET /nocors.js origin=" + s.A.URL) {
		t.Errorf("module request without Origin header")
	}
}

// Muted errors: a cross-origin classic script fetched without CORS
// reports "Script error." to window.onerror; with crossorigin and a
// passing CORS check the details are visible.
func TestMutedScriptErrors(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"B/throw.js":  {ct: "text/javascript", body: `throw new Error('SECRET_DETAIL')`},
		"B/cthrow.js": {ct: "text/javascript", body: `throw new Error('VISIBLE_DETAIL')`, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"A/": {body: `<script>onerror = function(msg, file, line, col, err){ console.log('ERR:' + msg + '|' + file + '|' + line + '|' + (err === null ? 'null' : typeof err)) }</script>
<script src="{B}/throw.js"></script>
<script src="{B}/cthrow.js" crossorigin></script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	if !waitLog(tp, "ERR:Script error.||0|null") {
		t.Errorf("muted error not reported as 'Script error.': %v", tp.logs.get("log "))
	}
	for _, l := range tp.logs.get("log ERR:") {
		if strings.Contains(l, "SECRET_DETAIL") {
			t.Errorf("cross-origin script error details leaked: %s", l)
		}
	}
	if !waitLog(tp, "ERR:Uncaught Error: VISIBLE_DETAIL") {
		t.Errorf("CORS script error details missing: %v", tp.logs.get("log "))
	}
}

// CSSOM: a cross-origin no-cors sheet's rules are unreadable, adding
// crossorigin later does not launder it, and a crossorigin sheet
// without CORS approval does not load.
func TestStyleSheetProvenance(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"B/s.css":  {ct: "text/css", body: `p { color: red }`},
		"B/c.css":  {ct: "text/css", body: `p { color: blue }`, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"A/me.css": {ct: "text/css", body: `p { color: green }`},
		"A/": {body: `<link rel=stylesheet href="{B}/s.css" id=x><link rel=stylesheet href="{B}/c.css" crossorigin id=c>
<link rel=stylesheet href="{B}/s.css?2" crossorigin id=f onerror="console.log('FAILED_LOAD')"><link rel=stylesheet href="/me.css" id=m>
<script>
function rules(id){ var s = document.getElementById(id).sheet; if (!s) return 'nosheet'; try { return s.cssRules.length } catch (e) { return e.name } }
onload = function(){
  console.log('X:' + rules('x') + ' C:' + rules('c') + ' M:' + rules('m'));
  document.getElementById('x').setAttribute('crossorigin', 'anonymous');
  console.log('XC:' + rules('x'));
};
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	for _, w := range []string{"X:SecurityError C:1 M:1", "FAILED_LOAD"} {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	for _, l := range tp.logs.get("log XC:") {
		if l == "1" {
			t.Errorf("crossorigin attribute laundered a no-cors style sheet")
		}
	}
}

// history.pushState may not rewrite the URL to another origin, and an
// opaque document may only change the fragment.
func TestPushStateOrigin(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/": {body: `<iframe sandbox="allow-scripts" src="/sb"></iframe><script>
try { history.pushState(null, '', '{B}/x'); console.log('CROSS:ok') } catch (e) { console.log('CROSS:' + e.name) }
</script>`},
		"A/sb": {body: `<script>
try { history.pushState(null, '', '/other'); console.log('SBPATH:ok') } catch (e) { console.log('SBPATH:' + e.name) }
try { history.pushState(null, '', '#frag'); console.log('SBFRAG:ok') } catch (e) { console.log('SBFRAG:' + e.name) }
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	for _, w := range []string{"CROSS:SecurityError", "SBPATH:SecurityError", "SBFRAG:ok"} {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	if u := tp.url(); u != s.A.URL+"/" {
		t.Errorf("top URL %s", u)
	}
}

// Blob URLs carry their creator's origin: a sandboxed (opaque) frame
// cannot fetch blob URLs created by its URL's origin.
func TestBlobURLOrigin(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/": {body: `<body><script>
var u = URL.createObjectURL(new Blob(['BLOB_SECRET'], {type: 'text/plain'}));
fetch(u).then(function(r){ return r.text() }).then(function(t){ console.log('OWN:' + t) });
var f = document.createElement('iframe'); f.sandbox = 'allow-scripts'; f.src = '/sb#' + encodeURIComponent(u);
document.body.appendChild(f);
</script>`},
		"A/sb": {body: `<script>
var u = decodeURIComponent(location.hash.slice(1));
fetch(u).then(function(r){ return r.text() }).then(function(t){ console.log('SB_READ:' + t) }, function(e){ console.log('SB_DENIED:' + e.name) });
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	if !waitLog(tp, "OWN:BLOB_SECRET") || !waitLog(tp, "SB_DENIED:TypeError") {
		t.Errorf("blob URL origin: %v", tp.logs.get(""))
	}
	noLog(t, tp, "SB_READ:", "sandboxed frame read its URL origin's blob")
}

// XHR/fetch from an about:blank frame use the inherited origin; fetch
// with credentials: 'include' needs ACAO = origin and ACAC: true.
func TestFetchCredentialsAndInheritedOrigin(t *testing.T) {
	s := newSecSites(t, map[string]secRoute{
		"A/data":  {ct: "text/plain", body: `SAME`},
		"B/star":  {ct: "text/plain", body: `STAR`, hdr: map[string]string{"Access-Control-Allow-Origin": "*"}},
		"B/exact": {ct: "text/plain", body: `EXACT`, hdr: map[string]string{"Access-Control-Allow-Origin": "{A}", "Access-Control-Allow-Credentials": "true"}},
		"B/put":   {ct: "text/plain", body: `PUT_OK`, hdr: map[string]string{"Access-Control-Allow-Origin": "{A}", "Access-Control-Allow-Methods": "PUT"}},
		"A/": {body: `<iframe id=f></iframe><script>
function go(name, p) { p.then(function(r){ return r.text() }).then(function(t){ console.log(name + ':' + t) }, function(e){ console.log(name + ':' + e.name) }) }
var fw = document.getElementById('f').contentWindow;
go('BLANK_SAME', fw.fetch('{A}/data'));
go('STAR_OMIT', fetch('{B}/star'));
go('STAR_INCLUDE', fetch('{B}/star', {credentials: 'include'}));
go('EXACT_INCLUDE', fetch('{B}/exact', {credentials: 'include'}));
go('PUT', fetch('{B}/put', {method: 'PUT'}));
</script>`},
	})
	tp := newWebPage(t)
	tp.load(s.A.URL + "/")
	for _, w := range []string{"BLANK_SAME:SAME", "STAR_OMIT:STAR", "STAR_INCLUDE:TypeError", "EXACT_INCLUDE:EXACT", "PUT:PUT_OK"} {
		if !waitLog(tp, w) {
			t.Errorf("missing %q in %v", w, tp.logs.get(""))
		}
	}
	if !s.requested("B OPTIONS /put origin=" + s.A.URL) {
		t.Errorf("no CORS preflight for PUT")
	}
}

// document.cookie in a cross-site frame uses a cross-site "site for
// cookies": SameSite=Lax (and default) cookies are not visible.
func TestDocumentCookieCrossSiteFrame(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/set":
			fmt.Fprint(w, `<script>document.cookie = 'lax=1; SameSite=Lax; Path=/'; console.log('SET:' + document.cookie)</script>`)
		case "/frame":
			fmt.Fprint(w, `<script>console.log('FRAMECOOKIE:' + location.hostname + ':' + document.cookie)</script>`)
		case "/top":
			fmt.Fprintf(w, `<iframe src="http://localhost:%s/frame"></iframe>`, r.URL.Query().Get("p"))
		}
	}))
	t.Cleanup(srv.Close)
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	tp := newWebPage(t)
	tp.load("http://localhost:" + port + "/set")
	if !waitLog(tp, "SET:lax=1") {
		t.Skipf("localhost not usable here: %v", tp.logs.get(""))
	}
	tp.load("http://localhost:" + port + "/top?p=" + port) // same-site frame
	if !waitLog(tp, "FRAMECOOKIE:localhost:lax=1") {
		t.Errorf("same-site frame cookie: %v", tp.logs.get(""))
	}
	tp.load("http://127.0.0.1:" + port + "/top?p=" + port) // cross-site frame
	if !waitLog(tp, "FRAMECOOKIE:localhost:") {
		t.Fatalf("cross-site frame did not run: %v", tp.logs.get(""))
	}
	n := 0
	for _, l := range tp.logs.get("log FRAMECOOKIE:localhost:") {
		if l == "lax=1" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("SameSite=Lax cookie visible to a cross-site frame: %v", tp.logs.get("log FRAMECOOKIE"))
	}
}
