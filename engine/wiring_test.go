package engine

import (
	"strings"
	"testing"

	"browser/platform"
)

// Engine <-> webapi wiring: rendering observers, implicit submission,
// image request state, synthetic activation, element scroll hook.

func TestWebRenderingObservers(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<body style="margin:0"><div id=box style="width:50%;height:20px"></div>
<div style="height:3000px"></div><div id=far style="height:10px">far</div><script>
new ResizeObserver(function(es){ console.log('resize:' + (Math.abs(es[0].contentRect.width - document.documentElement.clientWidth / 2) < 1) + ':' + innerWidth) }).observe(document.getElementById('box'));
new IntersectionObserver(function(es){ es.forEach(function(e){ console.log('io:' + e.isIntersecting) }) }).observe(document.getElementById('far'));
var mq = matchMedia('(max-width: 500px)');
mq.addEventListener('change', function(e){ console.log('mq:' + e.matches) });
</script></body>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("initial observations", func(d *Doc) bool {
		return tp.logs.has("log resize:true:800") && tp.logs.has("log io:false")
	})
	tp.SendInput(platform.ResizeEvent{W: 400, H: 600})
	tp.waitFor("resize + media change", func(d *Doc) bool {
		return tp.logs.has("log resize:true:400") && tp.logs.has("log mq:true")
	})
	tp.Eval(`window.scrollTo(0, 2900)`)
	tp.waitFor("intersection", func(d *Doc) bool { return tp.logs.has("log io:true") })
}

func TestWebImplicitSubmission(t *testing.T) {
	s := newServer(t, map[string]string{
		"/f": `<form action="/echo" method="get"><input id=q name=q><input type=submit name=go value=Go></form><script>
document.forms[0].addEventListener('formdata', function(e){ console.log('formdata'); e.formData.append('extra', 'x') });
document.forms[0].addEventListener('submit', function(e){ console.log('submit:' + (e.submitter && e.submitter.name)) });
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/f")
	tp.click("q")
	tp.typeText("hi")
	tp.key("Enter", 0)
	tp.waitFor("echo", func(d *Doc) bool { return strings.Contains(d.URL(), "/echo") && d.Loaded() })
	if u := tp.url(); !strings.HasSuffix(u, "/echo?q=hi&go=Go&extra=x") {
		t.Errorf("url %s", u)
	}
	if !tp.logs.has("log submit:go") || !tp.logs.has("log formdata") {
		t.Errorf("logs %v", tp.logs.get(""))
	}
}

func TestWebImageStateAndBrokenDrawImage(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<img id=ok src="/img.png"><img id=bad src="/nope.png"><canvas id=c></canvas><script>
var ok = document.getElementById('ok');
console.log('initial:' + ok.complete);
ok.decode().then(function(){ console.log('decoded:' + ok.naturalWidth) });
window.onload = function(){
  var bad = document.getElementById('bad');
  console.log('done:' + ok.complete + ':' + bad.complete + ':' + ok.naturalWidth + 'x' + ok.naturalHeight);
  var ctx = document.getElementById('c').getContext('2d');
  ctx.drawImage(ok, 0, 0);
  try { ctx.drawImage(bad, 0, 0); console.log('no-throw') } catch (e) { console.log('throw:' + e.name) }
  try { ctx.drawImage(new Image(), 0, 0); console.log('nosrc-ok') } catch (e) { console.log('nosrc-throw:' + e.name) }
  bad.decode().catch(function(e){ console.log('bad-decode:' + e.name) });
};
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("image results", func(d *Doc) bool {
		return tp.logs.has("log done:true:true:20x10") && tp.logs.has("log bad-decode:EncodingError")
	})
	for _, want := range []string{"log initial:false", "log decoded:20", "log throw:InvalidStateError", "log nosrc-ok"} {
		if !tp.logs.has(want) {
			t.Errorf("missing %q in %v", want, tp.logs.get(""))
		}
	}
}

func TestWebSyntheticActivation(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<input id=c type=checkbox><input id=c2 type=checkbox><a id=l href="/q">q</a><script>
document.getElementById('c').click();
document.getElementById('c2').dispatchEvent(new PointerEvent('click', {bubbles: true}));
console.log('checked:' + document.getElementById('c').checked + ':' + document.getElementById('c2').checked);
setTimeout(function(){ document.getElementById('l').click() }, 10);
</script>`,
		"/q": `<title>Q</title>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("navigated by el.click()", func(d *Doc) bool { return strings.HasSuffix(d.URL(), "/q") && d.Loaded() })
	if !tp.logs.has("log checked:true:true") {
		t.Errorf("logs %v", tp.logs.get(""))
	}
}

func TestWebElementScrollHook(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<div id=sc style="overflow:auto;height:100px;width:200px"><div id=in style="height:1000px">inner</div></div><script>
document.getElementById('sc').addEventListener('scroll', function(){ console.log('scroll-ev') });
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.Eval(`var sc = document.getElementById('sc'); sc.scrollTop = 5000; console.log('clamped:' + sc.scrollTop);
document.getElementById('in').style.height = '2000px'; console.log('after:' + sc.scrollTop)`)
	tp.waitFor("scroll", func(d *Doc) bool { return tp.logs.has("log clamped:900") && tp.logs.has("log scroll-ev") })
	if !tp.logs.has("log after:900") {
		t.Errorf("scroll offset not kept across relayout: %v", tp.logs.get(""))
	}
	tp.do(func(d *Doc) {
		if _, y := d.Layout().ScrollPosition(d.Document().GetElementByID("sc")); y != 900 {
			t.Errorf("tree scroll %v", y)
		}
		if len(d.ds.elemScroll) != 1 {
			t.Errorf("elemScroll %v", d.ds.elemScroll)
		}
	})
}

func TestConsoleFloodCapped(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<script>console.log('a'.repeat(1 << 20)); for (var i = 0; i < 30000; i++) console.log(i);</script>
<iframe srcdoc="<script>for (var i = 0; i < 30000; i++) console.log('f' + i)</script>"></iframe>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	all := tp.logs.get("")
	if len(all) > maxConsolePerDoc+2 {
		t.Errorf("%d console messages delivered", len(all))
	}
	for _, l := range all {
		if len(l) > maxConsoleMsgBytes+16 {
			t.Errorf("message of %d bytes", len(l))
		}
	}
	if !tp.logs.has("warn console output truncated: too many messages from this page") {
		t.Errorf("no page-level truncation notice")
	}
}

func TestWebImportMap(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<script type="importmap">{"imports": {"lib": "/js/lib.js", "pkg/": "/js/pkg/", "/js/old.js": "/js/new.js"},
 "scopes": {"/js/pkg/": {"lib": "/js/lib2.js"}}}</script>
<script type="importmap">{"imports": {"lib": "/js/ignored.js", "extra": "./js/extra.js"}}</script>
<script type="importmap">not json</script>
<script type="module">
import lib from 'lib';
import sub from 'pkg/sub.js';
import old from '/js/old.js';
import extra from 'extra';
console.log('im:' + lib + ':' + sub + ':' + old + ':' + extra);
import('nope').catch(function(e){ console.log('bare:' + e.name) });
</script>`,
		"/js/lib.js":     `export default 'lib1'`,
		"/js/lib2.js":    `export default 'lib2'`,
		"/js/pkg/sub.js": `import l from 'lib'; export default 'sub+' + l`,
		"/js/new.js":     `export default 'new'`,
		"/js/extra.js":   `export default 'extra'`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("modules", func(d *Doc) bool { return len(tp.logs.get("log bare:")) > 0 })
	if !tp.logs.has("log im:lib1:sub+lib2:new:extra") {
		t.Errorf("logs %v", tp.logs.get(""))
	}
	if !tp.logs.has("log bare:TypeError") {
		t.Errorf("bare specifier: %v", tp.logs.get("log bare:"))
	}
	if len(tp.logs.get("error Failed to parse import map")) != 1 {
		t.Errorf("invalid map not reported: %v", tp.logs.get("error"))
	}
}
