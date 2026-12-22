package engine

import (
	"strings"
	"testing"
	"time"

	"browser/platform"
)

// Tests against the real webapi script window.

func newWebPage(t *testing.T, mod ...func(*Config)) *testPage {
	t.Helper()
	if windowFactory == nil {
		t.Skip("webapi not linked")
	}
	return newTestPage(t, false, append([]func(*Config){func(c *Config) { c.ScriptingEnabled = true }}, mod...)...)
}

func logsJoined(tp *testPage) string { return strings.Join(tp.logs.get("log "), ",") }

func TestWebScriptOrdering(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<!DOCTYPE html><html><head>
<script>console.log("inline1")</script>
<script src="/slow.js"></script>
<script>console.log("inline2:" + (window.slowRan === true))</script>
<script defer src="/d1.js"></script>
<script async src="/async.js"></script>
<script type="module">console.log("module")</script>
<script defer src="/d2.js"></script>
<script nomodule>console.log("nomodule")</script>
<script>document.addEventListener("DOMContentLoaded", function(){ console.log("dcl:" + document.readyState) });
window.addEventListener("load", function(){ console.log("load:" + document.readyState) });</script>
</head><body><script>console.log("body:" + document.body.tagName)</script></body></html>`,
		"/slow.js":  "delay:150ms\nwindow.slowRan = true; console.log('slow')",
		"/d1.js":    "delay:100ms\nconsole.log('defer1:' + document.readyState)",
		"/d2.js":    "console.log('defer2')",
		"/async.js": "console.log('async')",
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	var got []string
	for _, l := range tp.logs.get("log ") {
		if l != "async" {
			got = append(got, l)
		}
	}
	want := "inline1,slow,inline2:true,body:BODY,defer1:interactive,module,defer2,dcl:interactive,load:complete"
	if strings.Join(got, ",") != want {
		t.Errorf("order\n got %v\nwant %v\nall: %v", strings.Join(got, ","), want, tp.logs.get(""))
	}
	if !tp.logs.has("log async") {
		t.Errorf("async did not run")
	}
}

func TestWebDocumentWrite(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p":    `<body><script>document.write('<p id="w">written</p><script src="/w.js"><\/script>')</script><script>console.log("next:" + !!document.getElementById("w") + ":" + window.wjs)</script></body>`,
		"/w.js": "window.wjs = 'ran'",
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	if !tp.logs.has("log next:true:ran") {
		t.Errorf("logs %v", tp.logs.get(""))
	}
}

func TestWebDynamicInsertion(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<body><div id=box>box</div><script>
var s = document.createElement('script'); s.src = '/dyn.js'; s.onload = function(){ console.log('script-onload') }; document.head.appendChild(s);
var i = document.createElement('script'); i.textContent = 'console.log("inline-dyn")'; document.head.appendChild(i);
console.log('after-inline');
var l = document.createElement('link'); l.rel = 'stylesheet'; l.href = '/s.css'; l.onload = function(){ console.log('css:' + getComputedStyle(document.getElementById('box')).width) }; document.head.appendChild(l);
var img = new Image(); img.onload = function(){ console.log('img:' + img.naturalWidth + 'x' + img.naturalHeight) }; img.src = '/img.png';
var bad = document.createElement('img'); bad.onerror = function(){ console.log('img-error') }; bad.src = '/nope.png'; document.body.appendChild(bad);
var st = document.createElement('style'); st.textContent = '#box{height:33px}'; document.head.appendChild(st);
console.log('h:' + document.getElementById('box').offsetHeight);
</script></body>`,
		"/dyn.js": "console.log('dyn-ext')",
		"/s.css":  "#box { width: 123px; display:block }",
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("all dynamic loads", func(d *Doc) bool {
		return tp.logs.has("log dyn-ext") && tp.logs.has("log script-onload") && tp.logs.has("log css:123px") &&
			tp.logs.has("log img:20x10") && tp.logs.has("log img-error")
	})
	j := logsJoined(tp)
	if !strings.Contains(j, "inline-dyn,after-inline") {
		t.Errorf("inline dynamic script not synchronous: %s", j)
	}
	if !tp.logs.has("log h:33") {
		t.Errorf("style element not applied synchronously: %s", j)
	}
}

func TestWebTypingEvents(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<input id=i><script>
var i = document.getElementById('i');
i.addEventListener('keydown', function(e){ console.log('kd:' + e.key) });
i.addEventListener('beforeinput', function(e){ if (e.data === 'z') e.preventDefault() });
i.addEventListener('input', function(e){ console.log('in:' + i.value + ':' + e.inputType) });
i.addEventListener('focus', function(){ console.log('focus') });
i.addEventListener('change', function(){ console.log('change:' + i.value) });
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.click("i")
	tp.typeText("azb")
	tp.key("Backspace", 0)
	tp.key("Tab", 0)
	tp.waitFor("change", func(d *Doc) bool { return tp.logs.has("log change:a") })
	want := "focus,kd:a,in:a:insertText,kd:z,kd:b,in:ab:insertText,kd:Backspace,in:a:deleteContentBackward,kd:Tab,change:a"
	if j := logsJoined(tp); j != want {
		t.Errorf("got  %s\nwant %s", j, want)
	}
}

func TestWebClickHandlersAndLinks(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<a id=l href="/q">q</a><a id=p href="/never">prevented</a><button id=b>b</button><script>
document.getElementById('p').addEventListener('click', function(e){ e.preventDefault(); console.log('prevented') });
document.getElementById('b').onclick = function(e){ console.log('button:' + e.clientX + ':' + e.isTrusted) };
</script>`,
		"/q": `<title>Q</title><script>console.log('on-q')</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.click("p")
	tp.click("b")
	tp.waitFor("button", func(d *Doc) bool {
		return tp.logs.has("log prevented") && strings.HasPrefix(logsJoined(tp), "prevented,button:")
	})
	if !strings.HasSuffix(logsJoined(tp), ":true") {
		t.Errorf("click not trusted: %s", logsJoined(tp))
	}
	tp.click("l")
	tp.waitFor("navigated", func(d *Doc) bool { return strings.HasSuffix(d.URL(), "/q") && tp.logs.has("log on-q") })
}

func TestWebFormSubmitFromScript(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<form id=f method=post action="/echo"><input name=a value="1 2"></form><script>
document.getElementById('f').addEventListener('submit', function(){ console.log('submit-event') });
setTimeout(function(){ document.getElementById('f').submit() }, 10);
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("echo", func(d *Doc) bool { return strings.HasSuffix(d.URL(), "/echo") && d.Loaded() })
	s.mu.Lock()
	body := s.body["/echo"]
	s.mu.Unlock()
	if body != "a=1+2" {
		t.Errorf("body %q", body)
	}
	if tp.logs.has("log submit-event") {
		t.Errorf("form.submit() fired submit event")
	}
}

func TestWebRunawayScript(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<script>console.log("before")</script><script>for(;;){}</script><script>console.log("after"); setTimeout(function(){ console.log("timer"); while(true){} }, 5); setTimeout(function(){ console.log("timer2") }, 50)</script>`,
	})
	tp := newWebPage(t, func(c *Config) { c.ScriptTimeLimit = 300 * time.Millisecond })
	start := time.Now()
	tp.load(s.URL + "/p")
	tp.waitFor("timer2", func(d *Doc) bool { return tp.logs.has("log timer2") })
	if !tp.logs.has("log after") || !tp.logs.has("log timer") {
		t.Errorf("logs %v", tp.logs.get(""))
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	tp.Eval("console.log('alive')")
	tp.waitFor("alive", func(d *Doc) bool { return tp.logs.has("log alive") })
}

func TestWebTimersRAFAndHistory(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<script>
setTimeout(function(){ console.log("t20") }, 20);
setTimeout(function(){ console.log("t5") }, 5);
setTimeout(function(){ console.log("t0") }, 0);
Promise.resolve().then(function(){ console.log("micro") });
var frames = 0;
requestAnimationFrame(function step(ts){ frames++; if (frames < 3) requestAnimationFrame(step); else console.log("raf3:" + (typeof ts)) });
window.addEventListener('popstate', function(e){ console.log('pop:' + JSON.stringify(e.state) + ':' + location.pathname) });
console.log("sync");
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("raf", func(d *Doc) bool { return tp.logs.has("log raf3:number") && tp.logs.has("log t20") })
	var order []string
	for _, l := range tp.logs.get("log ") {
		if !strings.HasPrefix(l, "raf") {
			order = append(order, l)
		}
	}
	if strings.Join(order, ",") != "sync,micro,t0,t5,t20" {
		t.Errorf("order %v", order)
	}
	tp.Eval(`history.pushState({a:1}, "", "/p2"); console.log("pushed:" + location.pathname + ":" + history.length)`)
	tp.waitFor("pushed", func(d *Doc) bool { return tp.logs.has("log pushed:/p2:2") })
	if !strings.HasSuffix(tp.url(), "/p2") {
		t.Errorf("url %s", tp.url())
	}
	tp.Back()
	tp.waitFor("popstate", func(d *Doc) bool { return tp.logs.has("log pop:null:/p") })
	tp.Forward()
	tp.waitFor("popstate forward", func(d *Doc) bool { return tp.logs.has(`log pop:{"a":1}:/p2`) })
	tp.Eval(`location.hash = "x"`)
	tp.waitFor("hash", func(d *Doc) bool { return strings.HasSuffix(d.URL(), "/p2#x") })
}

func TestWebScrollAndWheelEvents(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<body style="margin:0"><div style="height:4000px"></div><script>
window.addEventListener('wheel', function(e){ console.log('wheel:' + e.deltaY) });
window.addEventListener('scroll', function(){ console.log('scroll:' + window.scrollY) });
</script></body>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.SendInput(platform.WheelEvent{X: 10, Y: 10, DY: 100})
	tp.waitFor("scroll event", func(d *Doc) bool { return tp.logs.has("log wheel:100") && tp.logs.has("log scroll:100") })
	tp.Eval(`window.scrollTo(0, 250); console.log('sy:' + scrollY)`)
	tp.waitFor("scrollTo", func(d *Doc) bool { _, y := d.Scroll(); return y == 250 && tp.logs.has("log sy:250") })
}

func TestWebElementScrollSurvivesRelayout(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<div id=sc style="overflow:auto;height:100px;width:200px"><div style="height:1000px">inner</div></div><p id=x>x</p>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.Eval(`document.getElementById('sc').scrollTop = 300; document.getElementById('x').textContent = 'changed'; console.log('st:' + document.getElementById('sc').scrollTop)`)
	tp.waitFor("scrollTop", func(d *Doc) bool { return tp.logs.has("log st:300") })
	tp.do(func(d *Doc) {
		_, y := d.Layout().ScrollPosition(d.Document().GetElementByID("sc"))
		if y != 300 {
			t.Errorf("scroll lost after relayout: %v", y)
		}
	})
}
