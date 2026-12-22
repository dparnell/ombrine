package webapi_test

import (
	"testing"

	"browser/webapi/webapitest"
)

func TestSmoke(t *testing.T) {
	e := webapitest.New(t, `<!doctype html><title>T</title><body><div id=a class="x y">hi</div></body>`)
	e.Expect(`document.title`, "T")
	e.Expect(`document.getElementById('a').textContent`, "hi")
	e.Expect(`typeof window`, "object")
	e.Expect(`window === self && window === globalThis`, "true")
	e.Expect(`document.body instanceof HTMLBodyElement`, "true")
	e.Expect(`Object.prototype.toString.call(document.body)`, "[object HTMLBodyElement]")
	e.Expect(`document.querySelector('.x').id`, "a")
	e.Expect(`document.getElementById('a').classList.length`, "2")
	t.Log(e.ConsoleText())
}
