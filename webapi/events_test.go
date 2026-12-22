package webapi_test

import (
	"strings"
	"testing"

	"browser/dom"
	"browser/webapi"
)

func TestEventDispatchOrder(t *testing.T) {
	e := newEnv(t, `<div id=o><div id=i><span id=t>x</span></div></div>`)
	e.Run(`
	var log = [];
	function L(name) { return function(ev) { log.push(name + ':' + ev.eventPhase + ':' + (ev.currentTarget.id || ev.currentTarget.nodeName || 'window')) } }
	var o = document.getElementById('o'), i = document.getElementById('i'), t = document.getElementById('t');
	window.addEventListener('foo', L('wc'), true);
	document.addEventListener('foo', L('dc'), true);
	o.addEventListener('foo', L('oc'), true);
	o.addEventListener('foo', L('ob'));
	i.addEventListener('foo', L('ib'));
	t.addEventListener('foo', L('tb'));
	t.addEventListener('foo', L('tc'), true);
	document.addEventListener('foo', L('db'));
	window.addEventListener('foo', L('wb'));
	var ev = new Event('foo', {bubbles: true, cancelable: true});
	var r = t.dispatchEvent(ev);
	log.push('ret:' + r + ':' + ev.eventPhase + ':' + ev.currentTarget + ':' + (ev.target === t));
	`)
	e.Expect(`log.join(' ')`, "wc:1:window dc:1:#document oc:1:o tc:2:t tb:2:t ib:3:i ob:3:o db:3:#document wb:3:window ret:true:0:null:true")
	check(t, e,
		// non-bubbling event
		`log = []; t.dispatchEvent(new Event('foo')); log.join(' ')`, "wc:1:window dc:1:#document oc:1:o tc:2:t tb:2:t",
		// stopPropagation
		`log = []; o.addEventListener('bar', function(e){ e.stopPropagation(); log.push('o') }, true); t.addEventListener('bar', function(){ log.push('t') }); t.dispatchEvent(new Event('bar', {bubbles:true})); log.join()`, "o",
		// stopImmediatePropagation
		`log = []; t.addEventListener('baz', function(e){ log.push(1); e.stopImmediatePropagation() }); t.addEventListener('baz', function(){ log.push(2) }); t.dispatchEvent(new Event('baz')); log.join()`, "1",
		// preventDefault + return value
		`t.addEventListener('c', function(e){ e.preventDefault() }); t.dispatchEvent(new Event('c', {cancelable: true}))`, "false",
		`var pe = new Event('c'); t.dispatchEvent(pe) + ',' + pe.defaultPrevented`, "true,false",
		// once
		`var n = 0; t.addEventListener('once', function(){ n++ }, {once: true}); t.dispatchEvent(new Event('once')); t.dispatchEvent(new Event('once')); n`, "1",
		// passive: preventDefault ignored
		`var pev = new Event('p', {cancelable:true}); t.addEventListener('p', function(e){ e.preventDefault() }, {passive: true}); t.dispatchEvent(pev) + ',' + pev.defaultPrevented`, "true,false",
		// signal
		`var ac = new AbortController(); var m = 0; t.addEventListener('s', function(){ m++ }, {signal: ac.signal}); t.dispatchEvent(new Event('s')); ac.abort(); t.dispatchEvent(new Event('s')); m`, "1",
		// duplicate listeners are ignored, capture distinguishes
		`var k = 0; function h(){ k++ } t.addEventListener('d', h); t.addEventListener('d', h); t.addEventListener('d', h, true); t.dispatchEvent(new Event('d')); k`, "2",
		`t.removeEventListener('d', h); t.dispatchEvent(new Event('d')); k`, "3",
		// handleEvent objects
		`var obj = {c: 0, handleEvent: function(e){ this.c++ }}; t.addEventListener('h', obj); t.dispatchEvent(new Event('h')); obj.c`, "1",
		// composedPath
		`var path; t.addEventListener('cp', function(e){ path = e.composedPath().map(function(x){ return x.nodeName || 'Window' }).join() }); t.dispatchEvent(new Event('cp')); path`, "SPAN,DIV,DIV,BODY,HTML,#document,Window",
		// CustomEvent
		`var got; t.addEventListener('ce', function(e){ got = e.detail.x }); t.dispatchEvent(new CustomEvent('ce', {detail: {x: 42}})); got`, "42",
		// isTrusted false for script events; click() is untrusted
		`var tr; t.addEventListener('click', function(e){ tr = e.isTrusted + ':' + (e instanceof MouseEvent) + ':' + e.bubbles }); t.click(); tr`, "false:true:true",
		// dispatching an event twice / an event being dispatched
		`(function(){ var ev = new Event('x'); t.addEventListener('x', function(){ try { t.dispatchEvent(ev) } catch (e) { r = e.name } }); var r; t.dispatchEvent(ev); return r })()`, "InvalidStateError",
		// listeners added during dispatch on the same target are not run
		`var q = []; t.addEventListener('ad', function(){ q.push(1); t.addEventListener('ad', function(){ q.push(2) }) }); t.dispatchEvent(new Event('ad')); q.join()`, "1",
		// Event constructor
		`var ev2 = new Event('t'); ev2.bubbles + ',' + ev2.cancelable + ',' + ev2.composed + ',' + ev2.isTrusted + ',' + (ev2.timeStamp >= 0)`, "false,false,false,false,true",
		`(function(){ try { new Event() } catch (e) { return e.constructor.name } })()`, "TypeError",
		`new MouseEvent('click', {clientX: 5, button: 1, ctrlKey: true}).clientX + ',' + new MouseEvent('click', {button: 1}).button + ',' + new MouseEvent('x', {ctrlKey:true}).ctrlKey`, "5,1,true",
		`new KeyboardEvent('keydown', {key: 'a', code: 'KeyA'}).key + new KeyboardEvent('keydown', {key: 'a', code: 'KeyA'}).code`, "aKeyA",
		`new WheelEvent('wheel', {deltaY: 3}).deltaY`, "3",
		`new FocusEvent('focus', {relatedTarget: t}).relatedTarget === t`, "true",
		`new ErrorEvent('error', {message: 'm', error: 1}).message`, "m",
		`new PopStateEvent('popstate', {state: {a:1}}).state.a`, "1",
		`new UIEvent('x', {view: window, detail: 2}).view === window`, "true",
		`Event.NONE + Event.CAPTURING_PHASE + Event.AT_TARGET + Event.BUBBLING_PHASE`, "6",
		`new Event('x').cancelBubble`, "false",
		`typeof new Event('x').returnValue`, "boolean",
	)
	noErrors(t, e)
}

func TestEventHandlersAttributes(t *testing.T) {
	e := newEnv(t, `<form id=f name=myform><input id=i name=q value=v onclick="window.res = [this.id, typeof event, myform.id, document.myform.tagName, typeof getElementById].join()"></form>
	<a id=a href="#" onclick="return false">x</a><div id=d onclick="window.order.push('attr')"></div>`)
	check(t, e,
		`document.getElementById('i').click(); res`, "i,object,f,FORM,function",
		`typeof document.getElementById('i').onclick`, "function",
		`document.getElementById('i').onclick.name`, "onclick",
		`var ev = new MouseEvent('click', {cancelable: true}); document.getElementById('a').dispatchEvent(ev) + ',' + ev.defaultPrevented`, "false,true",
		// listener order: content attribute registered at parse, then addEventListener
		`window.order = []; var d = document.getElementById('d'); d.addEventListener('click', function(){ order.push('listener') }); d.click(); order.join()`, "attr,listener",
		// replacing the IDL handler keeps its position
		`order = []; d.onclick = function(){ order.push('idl') }; d.click(); order.join()`, "idl,listener",
		// setting to null removes
		`order = []; d.onclick = null; d.click(); order.join() + ':' + d.onclick`, "listener:null",
		// setAttribute compiles lazily
		`order = []; d.setAttribute('onclick', 'order.push("attr2")'); d.click(); order.join()`, "listener,attr2",
		// non-function values become null
		`d.onclick = 'x'; d.onclick`, "null",
		// window handlers
		`var w = 0; window.onfoo = 1; window.onload = function(){ w++ }; window.dispatchEvent(new Event('load')); w`, "1",
		`document.body.onload === window.onload`, "true",
		// onerror on window gets (msg, src, line, col, error)
		`var args; window.onerror = function(m, s, l, c, err) { args = [m, typeof s, typeof l, err && err.message].join('|'); return true }; setTimeout(function(){ throw new Error('bad') }, 0); 1`, "1",
	)
	e.Advance(1)
	check(t, e, `args`, "Uncaught Error: bad|string|number|bad")
	if len(e.Errors()) != 0 {
		t.Errorf("onerror returning true must cancel console report: %q", e.Errors())
	}
	// error event listener + exceptions in listeners don't stop dispatch
	e.Run(`
	window.onerror = null;
	var seen = [];
	window.addEventListener('error', function(ev){ seen.push(ev.message + '@' + ev.lineno + ':' + (ev.error instanceof Error)) });
	var el = document.getElementById('d');
	el.addEventListener('boom', function(){ throw new Error('first') });
	el.addEventListener('boom', function(){ seen.push('second ran') });
	el.dispatchEvent(new Event('boom'));
	`)
	check(t, e, `seen.join(' | ')`, "Uncaught Error: first@6:true | second ran")
	if errs := e.Errors(); len(errs) != 1 || !strings.Contains(errs[0], "first") {
		t.Errorf("errors: %q", errs)
	}
}

func TestEventTrustedFromEngine(t *testing.T) {
	e := newEnv(t, `<button id=b>x</button>`)
	e.Run(`var got; document.getElementById('b').addEventListener('click', function(ev){ got = [ev.isTrusted, ev.clientX, ev.ctrlKey, ev instanceof MouseEvent, ev.detail].join() })`)
	b := e.Doc.GetElementByID("b")
	ev := dom.NewEvent("click", true, true)
	ev.Interface = "MouseEvent"
	ev.Detail = &webapi.EventData{ClientX: 12, CtrlKey: true, Detail: 1}
	e.W.DispatchEvent(b, ev)
	e.Expect(`got`, "true,12,true,true,1")
	// key events
	e.Run(`var k; document.addEventListener('keydown', function(ev){ k = ev.key + ev.keyCode + ev.isTrusted })`)
	kev := dom.NewEvent("keydown", true, true)
	kev.Interface = "KeyboardEvent"
	kev.Detail = &webapi.EventData{Key: "Enter", KeyCode: 13}
	e.W.DispatchEvent(b, kev)
	e.Expect(`k`, "Enter13true")
	noErrors(t, e)
}

func TestEventFocus(t *testing.T) {
	e := newEnv(t, `<input id=a><input id=b><div id=c></div>`)
	check(t, e,
		`var log = []; ['focus','blur','focusin','focusout'].forEach(function(t){ document.addEventListener(t, function(e){ log.push(t + ':' + e.target.id) }, true) }); document.getElementById('a').focus(); document.activeElement.id`, "a",
		`document.getElementById('b').focus(); log.join()`, "focus:a,focusin:a,blur:a,focusout:a,focus:b,focusin:b",
		`document.getElementById('c').focus(); document.activeElement.id`, "b",
		`document.getElementById('b').blur(); document.activeElement === document.body`, "true",
	)
	noErrors(t, e)
}

func TestUnhandledRejection(t *testing.T) {
	e := newEnv(t, ``)
	e.Run(`var ur = []; window.addEventListener('unhandledrejection', function(e){ ur.push(String(e.reason)) }); Promise.reject(new Error('nope')); Promise.reject(1).catch(function(){})`)
	e.Expect(`ur.join()`, "Error: nope")
	errs := e.Errors()
	if len(errs) != 1 || !strings.Contains(errs[0], "Uncaught (in promise)") {
		t.Errorf("errors: %q", errs)
	}
}
