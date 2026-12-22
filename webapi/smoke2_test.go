package webapi_test

import (
	"testing"
	"time"

	"browser/webapi/webapitest"
)

func TestSmokeEventsTimers(t *testing.T) {
	e := webapitest.New(t, `<!doctype html><body><div id=a><span id=b>x</span></div></body>`)
	e.Run(`
	  var log = [];
	  var a = document.getElementById('a'), b = document.getElementById('b');
	  a.addEventListener('click', function(ev){ log.push('a-bubble:' + ev.eventPhase) });
	  a.addEventListener('click', function(ev){ log.push('a-capture:' + ev.eventPhase) }, true);
	  b.addEventListener('click', function(ev){ log.push('b:' + ev.eventPhase + ':' + ev.isTrusted) });
	  window.addEventListener('click', function(){ log.push('win') });
	  b.click();
	  setTimeout(function(){ log.push('t10') }, 10);
	  setTimeout(function(){ log.push('t0') }, 0);
	  Promise.resolve().then(function(){ log.push('micro') });
	  queueMicrotask(function(){ log.push('qm') });
	  log.push('sync');
	`)
	e.Expect(`log.join()`, "a-capture:1,b:2:false,a-bubble:3,win,sync,micro,qm")
	e.Advance(5 * time.Millisecond)
	e.Expect(`log.slice(7).join()`, "t0")
	e.Advance(10 * time.Millisecond)
	e.Expect(`log.slice(8).join()`, "t10")
	e.Expect(`String(getComputedStyle(b).display)`, "inline")
	e.Expect(`b.style.color = 'red'; b.getAttribute('style')`, "color: red;")
	e.Expect(`typeof b.getBoundingClientRect().width`, "number")
	e.Expect(`localStorage.setItem('k','v'); localStorage.k + localStorage.length`, "v1")
	e.Expect(`JSON.stringify(structuredClone({a:[1,{b:new Date(0)}]}))`, `{"a":[1,{"b":"1970-01-01T00:00:00.000Z"}]}`)
	e.Expect(`(function(){ try { document.createElement('1') } catch(e) { return e.name + ':' + (e instanceof DOMException) + ':' + e.code } })()`, "InvalidCharacterError:true:5")
	e.Run(`throw new Error('boom')`)
	if len(e.Errors()) != 1 {
		t.Errorf("errors: %q", e.Errors())
	}
	t.Log(e.ConsoleText())
}
