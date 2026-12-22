package engine

// Copied from audit/2026-12-22/testdata/security_audit_test.go (the six
// probes of the 2026-12-22 security audit, AUDIT.md), unchanged except for
// gofmt formatting. Further regression tests: security_test.go.

// Defensive regression probes: only loopback fixtures and synthetic markers.
// Expected assertions describe the secure behavior; failing assertions are evidence.
import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func auditObserved(tp *testPage, prefix string) bool {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(tp.logs.get("log "+prefix)) > 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestAuditCrossOriginJavascriptNavigation(t *testing.T) {
	child := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<script>
console.log('AUDIT_CHILD_READY');
try { parent.document.body; console.log('AUDIT_DIRECT_ALLOWED') }
catch(e) { console.log('AUDIT_DIRECT_BLOCKED:' + e.name) }
parent.location.href = "javascript:document.body.setAttribute('data-audit','child-script');console.log('AUDIT_PARENT_EXEC:'+location.origin)";
</script>`)
	}))
	defer child.Close()
	parent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<body><iframe src="%s/"></iframe></body>`, child.URL)
	}))
	defer parent.Close()
	tp := newWebPage(t)
	tp.load(parent.URL + "/")
	if !auditObserved(tp, "AUDIT_CHILD_READY") {
		t.Fatal("fixture did not execute")
	}
	if !tp.logs.has("log AUDIT_DIRECT_BLOCKED:SecurityError") {
		t.Errorf("direct-access control missing: %v", tp.logs.get(""))
	}
	if auditObserved(tp, "AUDIT_PARENT_EXEC:") {
		t.Errorf("cross-origin child script executed in parent origin: %v", tp.logs.get("log AUDIT_PARENT_EXEC:"))
	}
}

func auditSandboxPage(t *testing.T, childScript string) *testPage {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/parent":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<script>localStorage.setItem('audit','PARENT_STORAGE_SENTINEL');document.cookie='audit_cookie=COOKIE_SENTINEL; Path=/'</script><iframe sandbox="allow-scripts" src="/child"></iframe>`)
		case "/child":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<script>console.log('AUDIT_SANDBOX_ORIGIN:'+origin);"+childScript+"</script>")
		case "/private":
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "PARENT_FETCH_SENTINEL")
		}
	}))
	t.Cleanup(srv.Close)
	tp := newWebPage(t)
	tp.load(srv.URL + "/parent")
	if !auditObserved(tp, "AUDIT_SANDBOX_ORIGIN:") {
		t.Fatal("sandbox fixture did not execute")
	}
	if !tp.logs.has("log AUDIT_SANDBOX_ORIGIN:null") {
		t.Fatal("sandbox fixture is not opaque")
	}
	return tp
}

func TestAuditSandboxFetchOrigin(t *testing.T) {
	tp := auditSandboxPage(t, `fetch('/private',{credentials:'include'}).then(r=>r.text()).then(s=>console.log('AUDIT_SANDBOX_FETCH:'+s)).catch(e=>console.log('AUDIT_SANDBOX_DENIED:'+e.name));`)
	if auditObserved(tp, "AUDIT_SANDBOX_FETCH:") {
		t.Errorf("opaque sandbox read its URL-origin response without CORS: %v", tp.logs.get("log AUDIT_SANDBOX_FETCH:"))
	} else if !tp.logs.has("log AUDIT_SANDBOX_DENIED:TypeError") {
		t.Errorf("probe inconclusive: %v", tp.logs.get(""))
	}
}

func TestAuditSandboxStorageAndCookies(t *testing.T) {
	tp := auditSandboxPage(t, `
try { console.log('AUDIT_SANDBOX_STORAGE:'+localStorage.getItem('audit')) } catch(e) { console.log('AUDIT_STORAGE_DENIED:'+e.name) }
try { console.log('AUDIT_SANDBOX_COOKIE:'+document.cookie) } catch(e) { console.log('AUDIT_COOKIE_DENIED:'+e.name) }
`)
	if tp.logs.has("log AUDIT_SANDBOX_STORAGE:PARENT_STORAGE_SENTINEL") {
		t.Error("opaque sandbox accessed embedding-origin localStorage")
	}
	if strings.Contains(strings.Join(tp.logs.get("log AUDIT_SANDBOX_COOKIE:"), ","), "COOKIE_SENTINEL") {
		t.Error("opaque sandbox accessed embedding-origin document.cookie")
	}
}

func TestAuditOpaqueDataFrames(t *testing.T) {
	first := "data:text/html," + url.PathEscape(`<script>window.auditSecret='OTHER_OPAQUE_SENTINEL';</script>`)
	second := "data:text/html," + url.PathEscape(`<script>setTimeout(function(){try {parent.postMessage('AUDIT_DATA_READ:'+parent.frames[0].auditSecret,'*')} catch(e) {parent.postMessage('AUDIT_DATA_DENIED:'+e.name,'*')}},50)</script>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<script>onmessage=e=>console.log(e.data)</script><iframe src="%s"></iframe><iframe src="%s"></iframe>`, first, second)
	}))
	defer srv.Close()
	tp := newWebPage(t)
	tp.load(srv.URL + "/")
	if auditObserved(tp, "AUDIT_DATA_READ:") {
		t.Errorf("distinct opaque data documents treated as same-origin: %v", tp.logs.get("log AUDIT_DATA_READ:"))
	} else if !tp.logs.has("log AUDIT_DATA_DENIED:SecurityError") {
		t.Errorf("probe inconclusive: %v", tp.logs.get(""))
	}
}

func TestAuditCanvasCrossOriginAttribute(t *testing.T) {
	victim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		img.SetRGBA(0, 0, color.RGBA{R: 23, G: 45, B: 67, A: 255})
		if err := png.Encode(w, img); err != nil {
			t.Error(err)
		}
	}))
	defer victim.Close()
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<body><script>
var im = new Image();
im.onload = function(){
 var a=document.createElement('canvas'); a.width=a.height=1;
 var ac=a.getContext('2d'); ac.drawImage(im,0,0);
 try {ac.getImageData(0,0,1,1);console.log('AUDIT_CANVAS_CONTROL_ALLOWED')}
 catch(e){console.log('AUDIT_CANVAS_CONTROL:'+e.name)}
 im.setAttribute('crossorigin','anonymous');
 var b=document.createElement('canvas');b.width=b.height=1;
 var bc=b.getContext('2d');bc.drawImage(im,0,0);
 try {console.log('AUDIT_CANVAS_READ:'+bc.getImageData(0,0,1,1).data[0])}
 catch(e){console.log('AUDIT_CANVAS_DENIED:'+e.name)}
}; im.src='%s/pixel.png';
</script>`, victim.URL)
	}))
	defer attacker.Close()
	tp := newWebPage(t)
	tp.load(attacker.URL + "/")
	if !auditObserved(tp, "AUDIT_CANVAS_CONTROL:") {
		t.Fatalf("taint control failed: %v", tp.logs.get(""))
	}
	if !tp.logs.has("log AUDIT_CANVAS_CONTROL:SecurityError") {
		t.Error("initial cross-origin image was not tainted")
	}
	if auditObserved(tp, "AUDIT_CANVAS_READ:") {
		t.Errorf("crossorigin attribute laundered non-CORS pixels: %v", tp.logs.get("log AUDIT_CANVAS_READ:"))
	} else if !tp.logs.has("log AUDIT_CANVAS_DENIED:SecurityError") {
		t.Errorf("probe inconclusive: %v", tp.logs.get(""))
	}
}

func TestAuditModuleCORS(t *testing.T) {
	victim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, `export const secret='CROSS_ORIGIN_MODULE_SENTINEL';`)
	}))
	defer victim.Close()
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<script type="module">import {secret} from '%s/private.js';console.log('AUDIT_MODULE_READ:'+secret);</script>`, victim.URL)
	}))
	defer attacker.Close()
	tp := newWebPage(t)
	tp.load(attacker.URL + "/")
	if auditObserved(tp, "AUDIT_MODULE_READ:") {
		t.Errorf("cross-origin module imported without CORS: %v", tp.logs.get("log AUDIT_MODULE_READ:"))
	}
}
