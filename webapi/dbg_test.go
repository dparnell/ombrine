package webapi_test

import "testing"

func TestWindowNamedProps(t *testing.T) {
	e := newEnv(t, `<div id=foo>f</div><form name=fm></form><img name=pic><div id=addEventListener></div><div id=dup></div><span id=dup></span>`)
	check(t, e,
		`foo.textContent + window.foo.id + (typeof fm) + pic.tagName`, "ffooobjectIMG",
		`typeof addEventListener`, "function",
		`dup.length`, "2",
		`'foo' in window`, "true",
		`var d = document.createElement('div'); d.id = 'later'; document.body.appendChild(d); typeof later`, "object",
		`d.remove(); typeof window.later`, "undefined",
		`foo = 5; foo`, "5",
		`typeof Object.getPrototypeOf(Window.prototype)`, "object",
		`Object.prototype.toString.call(Object.getPrototypeOf(Window.prototype))`, "[object WindowProperties]",
		`window instanceof EventTarget`, "true",
	)
	noErrors(t, e)
}
