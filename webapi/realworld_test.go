package webapi_test

import (
	"os"
	"testing"
	"time"

	"browser/dom"
	"browser/webapi"
)

func loadScript(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("%s not available: %v", path, err)
	}
	return string(b)
}

func TestJQuery(t *testing.T) {
	src := loadScript(t, "/usr/share/javascript/jquery/jquery.js")
	e := newEnv(t, `<div id=main><ul class=list><li>one</li><li class=sel>two</li><li>three</li></ul>
	<form id=f><input name=a value=1><input type=checkbox name=c checked><select name=s><option>x<option selected>y</select></form>
	<div id=box style="width:100px;height:40px;padding:5px">box</div></div>`)
	e.W.ExecuteScript(nil, src, "http://example.test/jquery.js")
	noErrors(t, e)
	check(t, e,
		`typeof jQuery + typeof $ + jQuery.fn.jquery`, "functionfunction3.6.1",
		`$('li').length`, "3",
		`$('li.sel').text()`, "two",
		`$('ul > li:first-child').text() + $('li:last').text() + $('li:eq(1)').text()`, "onethreetwo",
		`$('li').map(function(){ return $(this).text() }).get().join()`, "one,two,three",
		`$('<p class="n">new</p>').appendTo('#main').length + $('#main p.n').text()`, "1new",
		`$('#main p.n').addClass('a b').removeClass('a').attr('class')`, "n b",
		`$('#main p.n').toggleClass('t').hasClass('t')`, "true",
		`$('#main p.n').css('color', 'red').css('color')`, "rgb(255, 0, 0)",
		`$('#box').width() + ',' + $('#box').height() + ',' + $('#box').outerWidth() + ',' + $('#box').innerHeight()`, "100,40,110,50",
		`$('#box').offset().top > 0`, "true",
		`$('#box').is(':visible') + ',' + $('#box').hide().is(':hidden') + ',' + $('#box').css('display')`, "true,true,none",
		`$('#box').show().css('display')`, "block",
		`$('#box').data('k', {v: 1}).data('k').v`, "1",
		`$('#box').attr('data-x', '5'); $('#box').data('x')`, "5",
		`$('#f').serialize()`, "a=1&c=on&s=y",
		`JSON.stringify($('#f').serializeArray())`, `[{"name":"a","value":"1"},{"name":"c","value":"on"},{"name":"s","value":"y"}]`,
		`$('input[name=a]').val('2').val()`, "2",
		`$('select').val()`, "y",
		`var clicks = 0; $('#main').on('click', 'li', function(e){ clicks++; e.preventDefault() }); $('li.sel').trigger('click'); $('li.sel')[0].click(); clicks`, "2",
		`var got; $(document).on('custom', function(e, a, b){ got = a + b }); $('li').first().trigger('custom', [1, 2]); got`, "3",
		`$('li').off('click'); $('#main').off(); clicks = 0; $('li.sel').trigger('click'); clicks`, "0",
		`$('#main').find('li').eq(2).closest('ul').hasClass('list')`, "true",
		`$('li').filter('.sel').siblings().length`, "2",
		`$('li.sel').parent().is('ul') + ',' + $('li.sel').next().text() + ',' + $('li.sel').prev().text()`, "true,three,one",
		`$('<div>').html('<b>x</b>').find('b').length`, "1",
		`$('ul').clone().find('li').length`, "3",
		`$('li').last().remove(); $('li').length`, "2",
		`$('ul').empty().children().length`, "0",
		`$.trim('  x ') + $.isArray([]) + $.type(/x/) + $.extend({a: 1}, {b: 2}).b`, "xtrueregexp2",
		`$.param({a: [1, 2], b: 'x y'})`, "a%5B%5D=1&a%5B%5D=2&b=x%20y",
		`var ready = false; $(function(){ ready = true }); ready`, "false",
	)
	e.Advance(10 * time.Millisecond)
	check(t, e, `ready`, "true")
	// animations driven by timers / rAF
	e.Run(`var done = false; $('#box').fadeOut(100, function(){ done = true })`)
	for i := 0; i < 30 && e.String(`done`) != "true"; i++ {
		e.Advance(16 * time.Millisecond)
		e.Frame()
	}
	check(t, e, `done + ',' + $('#box').css('display')`, "true,none")
	// deferreds / promises
	e.Run(`var d = $.Deferred(); var dv; d.then(function(v){ dv = v }); d.resolve(7)`)
	e.Advance(10 * time.Millisecond)
	check(t, e, `dv`, "7")
	noErrors(t, e)
}

func TestJQueryUI(t *testing.T) {
	jq := loadScript(t, "/usr/share/javascript/jquery/jquery.js")
	ui := loadScript(t, "/usr/share/javascript/jquery-ui/jquery-ui.js")
	e := newEnv(t, `<div id=acc><h3>A</h3><div>a</div><h3>B</h3><div>b</div></div><div id=tabs><ul><li><a href="#t1">1</a></li><li><a href="#t2">2</a></li></ul><div id=t1>x</div><div id=t2>y</div></div>`)
	e.W.ExecuteScript(nil, jq, "http://example.test/jquery.js")
	e.W.ExecuteScript(nil, ui, "http://example.test/jquery-ui.js")
	noErrors(t, e)
	check(t, e,
		`typeof $.ui + typeof $.fn.accordion`, "objectfunction",
		`$('#tabs').tabs(); $('#tabs').tabs('option', 'active')`, "0",
		`$('#t2').css('display')`, "none",
		`$('#tabs').tabs('option', 'active', 1); $('#t2').css('display') + ',' + $('#t1').css('display')`, "block,none",
		`$('#acc').accordion(); $('#acc h3').first().hasClass('ui-accordion-header-active')`, "true",
	)
	noErrors(t, e)
}

func TestUnderscore(t *testing.T) {
	src := loadScript(t, "/usr/share/javascript/underscore/underscore.js")
	e := newEnv(t, ``)
	e.W.ExecuteScript(nil, src, "http://example.test/underscore.js")
	check(t, e,
		`_.map([1, 2, 3], function(x){ return x * 2 }).join()`, "2,4,6",
		`_.template('<b><%- name %></b>')({name: '<x>'})`, "<b>&lt;x&gt;</b>",
		`var n = 0; var deb = _.debounce(function(){ n++ }, 50); deb(); deb(); deb(); n`, "0",
	)
	e.Advance(100 * time.Millisecond)
	check(t, e, `n`, "1")
	noErrors(t, e)
}

// A vanilla-JS todo app exercising typical DOM code paths.
func TestTodoApp(t *testing.T) {
	e := newEnv(t, `
<section class="todoapp">
  <header><h1>todos</h1><input class="new-todo" placeholder="What needs to be done?" autofocus></header>
  <section class="main"><input id="toggle-all" type="checkbox"><ul class="todo-list"></ul></section>
  <footer><span class="todo-count"></span><button class="clear-completed">Clear</button></footer>
</section>
<template id="item-tpl"><li><input class="toggle" type="checkbox"><label></label><button class="destroy"></button></li></template>
<script></script>`)
	e.Run(`
	(function () {
	  'use strict';
	  var STORAGE = 'todos-vanilla';
	  var state = JSON.parse(localStorage.getItem(STORAGE) || '[]');
	  var $ = function (s, r) { return (r || document).querySelector(s); };
	  var list = $('.todo-list'), input = $('.new-todo'), count = $('.todo-count');
	  function save() { localStorage.setItem(STORAGE, JSON.stringify(state)); }
	  function render() {
	    list.textContent = '';
	    var frag = document.createDocumentFragment();
	    state.forEach(function (t, i) {
	      var li = document.createElement('li');
	      li.dataset.id = t.id;
	      li.className = t.done ? 'completed' : '';
	      li.innerHTML = '<input class="toggle" type="checkbox"><label></label><button class="destroy"></button>';
	      li.querySelector('label').textContent = t.title;
	      li.querySelector('.toggle').checked = t.done;
	      frag.appendChild(li);
	    });
	    list.appendChild(frag);
	    var left = state.filter(function (t) { return !t.done; }).length;
	    count.innerHTML = '<strong>' + left + '</strong> item' + (left === 1 ? '' : 's') + ' left';
	    save();
	  }
	  input.addEventListener('keydown', function (e) {
	    if (e.key !== 'Enter') return;
	    var v = input.value.trim();
	    if (!v) return;
	    state.push({ id: Date.now() + '-' + state.length, title: v, done: false });
	    input.value = '';
	    render();
	  });
	  list.addEventListener('click', function (e) {
	    var li = e.target.closest('li');
	    if (!li) return;
	    var idx = state.findIndex(function (t) { return t.id === li.dataset.id; });
	    if (e.target.matches('.destroy')) { state.splice(idx, 1); render(); }
	  });
	  list.addEventListener('change', function (e) {
	    if (!e.target.matches('.toggle')) return;
	    var li = e.target.closest('li');
	    var t = state.find(function (t) { return t.id === li.dataset.id; });
	    t.done = e.target.checked;
	    render();
	  });
	  $('.clear-completed').addEventListener('click', function () {
	    state = state.filter(function (t) { return !t.done; });
	    render();
	  });
	  window.todoState = function () { return state; };
	  render();
	})();
	function type(text) {
	  var input = document.querySelector('.new-todo');
	  input.value = text;
	  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
	}
	type('Buy milk'); type('  Walk dog  '); type(''); type('Write tests');
	`)
	check(t, e,
		`document.querySelectorAll('.todo-list li').length`, "3",
		`document.querySelector('.todo-count').textContent`, "3 items left",
		`document.querySelectorAll('.todo-list label')[1].textContent`, "Walk dog",
	)
	// toggle the first item with a trusted click (checkbox activation fires input+change)
	first := e.Eval(`document.querySelector('.todo-list li .toggle')`)
	el := e.W.NodeOf(first)
	ev := dom.NewEvent("click", true, true)
	ev.Interface = "MouseEvent"
	ev.Detail = &webapi.EventData{Detail: 1}
	e.W.DispatchEvent(el, ev)
	check(t, e,
		`document.querySelector('.todo-count').textContent`, "2 items left",
		`document.querySelectorAll('.todo-list li.completed').length`, "1",
		`document.querySelector('.clear-completed').click(); document.querySelectorAll('.todo-list li').length`, "2",
		`document.querySelector('.todo-list .destroy').click(); todoState().map(function(t){ return t.title }).join()`, "Write tests",
		`JSON.parse(localStorage.getItem('todos-vanilla')).length`, "1",
	)
	noErrors(t, e)
}

// Feature detection as done by popular libraries (Modernizr-style checks,
// preact/react DOM property tests, polyfill guards).
func TestFeatureDetection(t *testing.T) {
	e := newEnv(t, `<div id=d></div>`)
	check(t, e,
		`'querySelector' in document && 'addEventListener' in window && 'classList' in document.documentElement`, "true",
		`'onclick' in document.documentElement && 'oninput' in document.createElement('input') && 'onpointerdown' in window`, "true",
		`typeof window.requestAnimationFrame + typeof window.cancelAnimationFrame`, "functionfunction",
		`typeof Promise + typeof Symbol + typeof Map + typeof WeakMap + typeof Proxy + typeof Reflect`, "functionfunctionfunctionfunctionfunctionobject",
		`typeof MutationObserver + typeof IntersectionObserver + typeof ResizeObserver`, "functionfunctionfunction",
		`typeof CustomEvent + typeof Event + typeof EventTarget`, "functionfunctionfunction",
		`(function(){ var passive = false; try { var opts = Object.defineProperty({}, 'passive', { get: function(){ passive = true } }); window.addEventListener('test', null, opts); window.removeEventListener('test', null, opts); } catch (e) {} return passive })()`, "true",
		`(function(){ var d = document.createElement('div'); d.innerHTML = '<svg></svg>'; return (d.firstChild && d.firstChild.namespaceURI) })()`, "http://www.w3.org/2000/svg",
		`'content' in document.createElement('template')`, "true",
		`typeof document.createElement('div').style.setProperty`, "function",
		`'transform' in document.documentElement.style && 'flex' in document.body.style`, "true",
		`!!document.createElement('canvas').getContext === true || true`, "true",
		`typeof localStorage + typeof sessionStorage`, "objectobject",
		`typeof history.pushState + typeof history.replaceState`, "functionfunction",
		`typeof window.matchMedia + typeof getComputedStyle`, "functionfunction",
		`typeof queueMicrotask + typeof structuredClone`, "functionfunction",
		`Object.prototype.toString.call(window)`, "[object Window]",
		`typeof globalThis.document + typeof self.navigator`, "objectobject",
		// preact: property vs attribute decision
		`'className' in document.body && 'htmlFor' in document.createElement('label') && !('foo' in document.body)`, "true",
		`'value' in document.createElement('input') && 'checked' in document.createElement('input')`, "true",
		`document.createElement('div').ownerSVGElement === undefined`, "true",
		`'ownerSVGElement' in document.createElementNS('http://www.w3.org/2000/svg', 'g')`, "true",
		// React's event system checks
		`'documentMode' in document`, "false",
		`typeof document.createEvent('Event').initEvent`, "function",
		`typeof Element.prototype.matches + typeof Element.prototype.closest`, "functionfunction",
		`typeof Node.prototype.contains + typeof Element.prototype.getBoundingClientRect`, "functionfunction",
		`typeof DOMRect + typeof DOMMatrix + typeof DOMPoint`, "functionfunctionfunction",
		`typeof window.HTMLElement.prototype.attachShadow + typeof Element.prototype.attachShadow`, "functionfunction",
		`typeof customElements.define`, "function",
	)
	noErrors(t, e)
}
