package webapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"browser/dom"
	"browser/netload"
	"browser/webapi/webapitest"
)

func TestMicrotasksBetweenTrustedListeners(t *testing.T) {
	e := newEnv(t, `<div id=d></div>`)
	e.Run(`var log = []; var d = document.getElementById('d');
	d.addEventListener('x', function(){ log.push('l1'); Promise.resolve().then(function(){ log.push('m1') }) });
	d.addEventListener('x', function(){ log.push('l2') });`)
	e.W.DispatchEvent(e.Doc.GetElementByID("d"), dom.NewEvent("x", false, false))
	e.Expect(`log.join()`, "l1,m1,l2")
	// synthetic dispatch from script: microtasks run after the outer script
	e.Expect(`log = []; d.dispatchEvent(new Event('x')); log.join()`, "l1,l2")
	e.Expect(`log.join()`, "l1,l2,m1")
}

func TestScriptErrorsReporting(t *testing.T) {
	e := newEnv(t, ``)
	e.Run(`var errs = []; window.addEventListener('error', function(e){ errs.push(e.message + '|' + e.filename + '|' + e.lineno) })`)
	e.W.ExecuteScript(nil, "var x = ;", "http://example.test/bad.js")
	e.W.ExecuteScript(nil, "\n\nundefinedFn()", "http://example.test/ref.js")
	e.Expect(`errs.join('\n')`, "Uncaught SyntaxError: Unexpected token ';'|http://example.test/bad.js|1\nUncaught ReferenceError: undefinedFn is not defined|http://example.test/ref.js|3")
	if n := len(e.Errors()); n != 2 {
		t.Errorf("errors %q", e.Errors())
	}
}

func TestDynamicScriptsAndModules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ext.js":
			w.Header().Set("Content-Type", "text/javascript")
			w.Write([]byte(`window.extRan = (window.extRan || 0) + 1; window.extCurrent = document.currentScript && document.currentScript.id;`))
		case "/mod.js":
			w.Header().Set("Content-Type", "text/javascript")
			w.Write([]byte(`export const answer = 42; export default function hi() { return 'hi' }`))
		case "/dep.js":
			w.Header().Set("Content-Type", "text/javascript")
			w.Write([]byte(`import { answer } from './mod.js'; window.depAnswer = answer;`))
		case "/404.js":
			http.NotFound(w, r)
		default:
			w.Write([]byte(`<!doctype html><body></body>`))
		}
	}))
	defer srv.Close()
	e := webapitest.New(t, `<!doctype html><body></body>`, webapitest.Options{URL: srv.URL + "/", Loader: netload.NewLoader()})
	// inline dynamic script runs synchronously on insertion
	e.Expect(`var s = document.createElement('script'); s.textContent = 'window.inl = document.currentScript === s'; document.body.appendChild(s); window.inl`, "true")
	// moving it again does not re-run
	e.Expect(`window.inl = 0; document.head.appendChild(s); window.inl`, "0")
	// non-JS type does not run
	e.Expect(`var t = document.createElement('script'); t.type = 'text/template'; t.textContent = 'window.tpl = 1'; document.body.appendChild(t); typeof window.tpl`, "undefined")
	// external dynamic script loads asynchronously, then fires load
	e.Run(`var ev = []; var x = document.createElement('script'); x.id = 'xs'; x.src = '/ext.js'; x.onload = function(){ ev.push('load') }; document.head.appendChild(x);
	var bad = document.createElement('script'); bad.src = '/404.js'; bad.onerror = function(){ ev.push('error') }; document.head.appendChild(bad);`)
	if !e.WaitJS(5*time.Second, `ev.length == 2`) {
		t.Fatalf("scripts did not load: %s", e.ConsoleText())
	}
	e.Expect(`window.extRan + ':' + window.extCurrent + ':' + ev.sort().join()`, "1:xs:error,load")
	// modules: static import resolved against the module URL, dynamic import()
	e.W.ExecuteModule(nil, `import hi, { answer } from '/mod.js'; window.modResult = hi() + answer;`, srv.URL+"/inline-module")
	e.Expect(`window.modResult`, "hi42")
	e.Run(`import('/dep.js').then(function(){ window.dynDone = depAnswer })`)
	if !e.WaitJS(5*time.Second, `window.dynDone === 42`) {
		t.Fatalf("dynamic import failed: %s", e.ConsoleText())
	}
	if errs := e.Errors(); len(errs) != 0 && !strings.Contains(strings.Join(errs, ""), "404") {
		t.Errorf("errors: %q", errs)
	}
}
