package engine

import "testing"

// Module scripts run in order, including those after modules with static
// imports and top-level await in dependencies.
func TestWebModuleScriptsAfterImports(t *testing.T) {
	s := newServer(t, map[string]string{
		"/p": `<script type="module">import x from '/dep.js'; console.log('m1:' + x)</script>
<script type="module">console.log('m2')</script>
<script type="module">import y from './tla.js'; console.log('m3:' + y)</script>
<script type="module" src="/ext.js"></script>
<script>window.addEventListener('load', function(){ console.log('load') })</script>`,
		"/dep.js": `export default 7`,
		"/tla.js": `const v = await Promise.resolve(5); export default v`,
		"/ext.js": `import z from '/dep.js'; console.log('m4:' + z)`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/p")
	tp.waitFor("load", func(d *Doc) bool { return tp.logs.has("log load") })
	if got := logsJoined(tp); got != "m1:7,m2,m3:5,m4:7,load" {
		t.Errorf("order %q (all: %v)", got, tp.logs.get(""))
	}
}
