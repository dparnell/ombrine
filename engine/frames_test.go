package engine

import (
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"browser/platform"
)

// Nested browsing contexts: loading, scripting access, postMessage,
// sandboxing, painting and input routing.

// childDoc returns the only (or first) child frame document of the page.
func childDoc(d *Doc) *docState {
	for _, c := range d.ds.childFrames() {
		return c
	}
	return nil
}

func pixelAt(img *image.RGBA, x, y int) color.RGBA {
	return img.RGBAAt(x, y)
}

func TestFrameSrcdocAndSrc(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<body style="margin:0">
<iframe id=f1 style="border:0;width:200px;height:100px;display:block" srcdoc="<body style='margin:0;background:rgb(0,255,0)'><p id=x>hello</p><script>parent.postMessage('from-srcdoc:' + document.getElementById('x').textContent, '*')</script>"></iframe>
<iframe id=f2 src="/child" style="border:0;width:200px;height:100px;display:block"></iframe>
<script>
var f1 = document.getElementById('f1'), f2 = document.getElementById('f2');
addEventListener('message', function(e){ console.log('msg:' + e.data + ':' + (e.origin === location.origin) + ':' + (e.source === f1.contentWindow)) });
f1.addEventListener('load', function(){ console.log('f1load') });
f2.onload = function(){ console.log('f2load:' + f2.contentDocument.getElementById('c').textContent) };
onload = function(){ console.log('parentload:' + frames.length + ':' + (frames[1] === f2.contentWindow) + ':' + f2.contentWindow.childVar) };
</script>`,
		"/child": `<body style="margin:0;background:rgb(0,0,255)"><div id=c>child</div><script>
window.childVar = 42;
window.childFn = function(a){ return a.x * 2 };
document.body.addEventListener('ping', function(e){ console.log('ping:' + e.detail.n + ':' + (e instanceof CustomEvent)) });
console.log('child:' + (parent !== window) + ':' + (top === parent) + ':' + (window.frameElement && frameElement.id));
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("parent load", func(d *Doc) bool { return tp.logs.has("log parentload:2:true:42") })
	for _, want := range []string{"log msg:from-srcdoc:hello:true:true", "log f1load", "log f2load:child", "log child:true:true:f2"} {
		if !tp.logs.has(want) {
			t.Errorf("missing %q in %v", want, tp.logs.get("log "))
		}
	}
	// same-origin access through the membrane: functions, objects, DOM
	tp.Eval(`var w2 = document.getElementById('f2').contentWindow;
console.log('fn:' + w2.childFn({x: 21}));
w2.document.getElementById('c').textContent = 'changed';
w2.document.body.addEventListener('ping', function(e){ console.log('parent-ping:' + e.detail.n) });
w2.document.body.dispatchEvent(new CustomEvent('ping', {detail: {n: 7}}));`)
	tp.waitFor("membrane", func(d *Doc) bool {
		return tp.logs.has("log fn:42") && tp.logs.has("log ping:7:true") && tp.logs.has("log parent-ping:7")
	})
	tp.do(func(d *Doc) {
		var c2 *docState
		for _, c := range d.ds.childFrames() {
			if c.frameEl.ID() == "f2" {
				c2 = c
			}
		}
		if c2 == nil || c2.doc.GetElementByID("c").TextContent() != "changed" {
			t.Errorf("child DOM not changed")
		}
	})
	// frames are painted into their boxes
	img, err := tp.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	if c := pixelAt(img, 100, 80); c.G < 200 || c.R > 50 || c.B > 50 {
		t.Errorf("srcdoc frame pixel %v", c)
	}
	if c := pixelAt(img, 100, 150); c.B < 200 || c.R > 50 || c.G > 50 {
		t.Errorf("src frame pixel %v", c)
	}
	if c := pixelAt(img, 300, 50); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("outside pixel %v", c)
	}
	// removing the frame destroys its document
	tp.Eval(`document.getElementById('f2').remove()`)
	tp.waitFor("frame removed", func(d *Doc) bool { return len(d.ds.frames) == 1 && len(tp.Page.allDocs()) == 2 })
}

func TestFrameCrossOrigin(t *testing.T) {
	var aURL, bURL string // two servers: two origins
	html := func(body func() string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(body()))
		}
	}
	b := httptest.NewServer(html(func() string {
		return `<p>other</p><script>
addEventListener('message', function(e){
  console.log('child-got:' + e.data + ':' + (e.origin === '` + aURL + `'));
  e.source.postMessage('reply', e.origin);
});
try { parent.document; console.log('child-access:ok') } catch (e) { console.log('child-access:' + e.name) }
try { console.log('child-top:' + top.location.href) } catch (e) { console.log('child-top:' + e.name) }
console.log('child-fe:' + window.frameElement);
</script>`
	}))
	t.Cleanup(b.Close)
	a := httptest.NewServer(html(func() string {
		return `<iframe id=f src="` + bURL + `/child"></iframe><script>
addEventListener('message', function(e){ console.log('parent-got:' + e.data + ':' + (e.origin === '` + bURL + `')) });
onload = function(){
  var f = document.getElementById('f');
  console.log('cd:' + f.contentDocument);
  try { f.contentWindow.document; console.log('pd:ok') } catch (e) { console.log('pd:' + e.name) }
  try { f.contentWindow.foo = 1; console.log('set:ok') } catch (e) { console.log('set:' + e.name) }
  console.log('len:' + f.contentWindow.length + ':' + (f.contentWindow.parent === window) + ':' + (f.contentWindow.top === window));
  f.contentWindow.postMessage('wrong', 'http://wrong.example');
  f.contentWindow.postMessage('hello', '` + bURL + `');
};
</script>`
	}))
	t.Cleanup(a.Close)
	aURL, bURL = a.URL, b.URL

	tp := newWebPage(t)
	tp.load(aURL + "/")
	tp.waitFor("messages", func(d *Doc) bool {
		return tp.logs.has("log child-got:hello:true") && tp.logs.has("log parent-got:reply:true")
	})
	for _, want := range []string{"log cd:null", "log pd:SecurityError", "log set:SecurityError", "log len:0:true:true",
		"log child-access:SecurityError", "log child-top:SecurityError", "log child-fe:null"} {
		if !tp.logs.has(want) {
			t.Errorf("missing %q in %v", want, tp.logs.get("log "))
		}
	}
	time.Sleep(50 * time.Millisecond)
	tp.idle()
	for _, l := range tp.logs.get("log child-got:wrong") {
		t.Errorf("message with a wrong targetOrigin was delivered: %s", l)
	}
}

func TestFrameSandbox(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<iframe id=a sandbox="allow-same-origin" srcdoc="<script>parent.console.log('noscripts-ran')</script><p>x</p>"></iframe>
<iframe id=b sandbox="allow-scripts" srcdoc="<script>console.log('sb-ran:' + origin); try { parent.document; console.log('sb-access') } catch (e) { console.log('sb-blocked:' + e.name) }</script>"></iframe>
<iframe id=c sandbox="allow-scripts allow-same-origin" srcdoc="<script>console.log('so:' + (parent.document.getElementById('c') === frameElement))</script>"></iframe>
<script>onload = function(){ console.log('loaded:' + document.getElementById('a').contentDocument.querySelector('p').textContent + ':' + document.getElementById('b').contentDocument) }</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("sandboxed frames", func(d *Doc) bool { return tp.logs.has("log loaded:x:null") })
	for _, want := range []string{"log sb-ran:null", "log sb-blocked:SecurityError", "log so:true"} {
		if !tp.logs.has(want) {
			t.Errorf("missing %q in %v", want, tp.logs.get("log "))
		}
	}
	if tp.logs.has("log noscripts-ran") {
		t.Errorf("script ran in a sandbox without allow-scripts")
	}
}

func TestFrameInputRouting(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<body style="margin:0"><iframe id=f style="border:0;width:300px;height:200px;display:block;margin:20px" srcdoc="<body style='margin:0'><button id=b style='display:block;width:100px;height:50px' onclick='console.log(&quot;clicked-in-frame:&quot; + event.clientX + &quot;,&quot; + event.clientY)'>B</button><input id=i style='display:block;margin:0;width:100px;height:20px'><div style='height:2000px'></div>"></iframe>
<input id=top></body>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	mouse := func(x, y int) {
		tp.SendInput(platform.MouseEvent{X: x, Y: y, Kind: platform.MouseMove})
		tp.SendInput(platform.MouseEvent{X: x, Y: y, Kind: platform.MouseDown, Button: platform.ButtonLeft, Buttons: 1})
		tp.SendInput(platform.MouseEvent{X: x, Y: y, Kind: platform.MouseUp, Button: platform.ButtonLeft})
	}
	mouse(30, 30)
	tp.waitFor("click in frame", func(d *Doc) bool { return tp.logs.has("log clicked-in-frame:10,10") })
	mouse(40, 80) // the input at frame y 50..70+
	tp.typeText("ab")
	tp.waitFor("typing in frame", func(d *Doc) bool {
		c := childDoc(d)
		return c != nil && c.doc.GetElementByID("i").Value() == "ab"
	})
	tp.do(func(d *Doc) {
		if d.Document().GetElementByID("top").Value() != "" {
			t.Errorf("top input got text")
		}
	})
	// wheel over the frame scrolls the frame
	tp.SendInput(platform.WheelEvent{X: 100, Y: 100, DY: 120})
	tp.waitFor("frame scroll", func(d *Doc) bool { c := childDoc(d); return c != nil && c.scrollY > 0 })
	// clicking the top document moves keyboard focus back
	tp.click("top")
	tp.typeText("z")
	tp.waitFor("top typing", func(d *Doc) bool { return d.Document().GetElementByID("top").Value() == "z" })
}
