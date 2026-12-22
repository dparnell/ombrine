package webapi_test

import (
	"net/http"
	"net/url"
	"testing"

	"browser/netload"
)

func TestMiscDOM(t *testing.T) {
	e := newEnv(t, `<div id=d><p>a</p><p>b <i>c</i></p></div><table id=t><tr><td>1</td></tr></table>`)
	check(t, e,
		`var d = document.getElementById('d'); d.textContent = null; d.childNodes.length`, "0",
		`d.innerHTML = '<p>x</p><p>y</p>'; d.innerText`, "x\n\ny",
		`d.innerText = 'l1\nl2'; d.innerHTML`, "l1<br>l2",
		`d.outerHTML = '<span id=d2>o</span>'; document.getElementById('d2').textContent + (document.getElementById('d') === null)`, "otrue",
		`document.querySelectorAll('td').forEach === NodeList.prototype.forEach`, "true",
		`var tb = document.getElementById('t'); tb.rows.length + ',' + tb.tBodies.length + ',' + tb.rows[0].cells[0].textContent`, "1,1,1",
		`var r = tb.insertRow(-1); r.insertCell(0).textContent = '2'; tb.rows.length + ',' + r.rowIndex + ',' + r.cells[0].cellIndex`, "2,1,0",
		`tb.createTHead().insertRow(0).insertCell(0).textContent = 'h'; tb.tHead.rows.length + ',' + tb.rows[0].textContent`, "1,h",
		`tb.deleteRow(0); tb.rows.length`, "2",
		`var rg = document.createRange(); var p = document.createElement('p'); p.innerHTML = 'hello <b>bold</b> world'; document.body.appendChild(p); rg.setStart(p.firstChild, 2); rg.setEnd(p.lastChild, 3); rg.toString()`, "llo bold wo",
		`rg.cloneContents().textContent`, "llo bold wo",
		`rg.extractContents().childNodes.length + ':' + p.innerHTML`, "3:herld",
		`rg.collapsed + ',' + rg.startOffset`, "true,1",
		`var frag = document.createRange().createContextualFragment('<i>f</i>'); frag.firstChild.tagName`, "I",
		`var sel = getSelection(); sel.selectAllChildren(p); sel.rangeCount + sel.type + sel.toString()`, "1Rangeherld",
		`sel.removeAllRanges(); sel.rangeCount`, "0",
		`typeof document.all`, "undefined",
		`'onclick' in document && 'onload' in window && 'onscroll' in document.body && 'onmouseenter' in document.createElement('div')`, "true",
		`var m = new DOMMatrix([1, 0, 0, 1, 10, 20]); m.translate(5, 5).e + ',' + m.inverse().f + ',' + m.is2D`, "15,-20,true",
		`new DOMMatrix('translate(10px, 5px) scale(2)').a + ',' + new DOMMatrix('translate(10px, 5px)').f`, "2,5",
		`new DOMPoint(1, 2).matrixTransform(new DOMMatrix().translate(1, 1)).x`, "2",
		`DOMRect.fromRect({x: 1, y: 2, width: 3, height: 4}).bottom`, "6",
		`var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); svg.setAttribute('width', '100'); svg.innerHTML = '<rect x="10" y="10" width="20" height="30"/>'; document.body.appendChild(svg); var bb = svg.firstChild.getBBox(); [bb.x, bb.y, bb.width, bb.height].join()`, "10,10,20,30",
		`svg.firstChild.width.baseVal.value + ',' + svg.firstChild.x.animVal.value`, "20,10",
		`svg.firstChild.ownerSVGElement === svg`, "true",
		`typeof svg.createSVGPoint().matrixTransform`, "function",
		`var path = document.createElementNS('http://www.w3.org/2000/svg', 'path'); path.setAttribute('d', 'M0 0 L100 0'); svg.appendChild(path); path.getTotalLength() + ',' + path.getPointAtLength(50).x`, "100,50",
	)
	noErrors(t, e)
}

func TestCookiesHttpOnly(t *testing.T) {
	e := newEnv(t, ``)
	jar := e.Ld.Jar.(*netload.CookieJar)
	u, _ := url.Parse("http://example.test/")
	jar.SetCookies(u, []*http.Cookie{{Name: "sess", Value: "secret", HttpOnly: true, Path: "/"}, {Name: "vis", Value: "1", Path: "/"}})
	check(t, e,
		`document.cookie`, "vis=1",
		`document.cookie = 'sess=hijack'; document.cookie`, "vis=1",
		`document.cookie = 'n=2; max-age=0'; document.cookie = 'x=y'; document.cookie`, "vis=1; x=y",
	)
	found := false
	for _, c := range jar.Cookies(u) {
		if c.Name == "sess" && c.Value == "secret" {
			found = true
		}
	}
	if !found {
		t.Error("HttpOnly cookie was overwritten by script")
	}
}

func TestSelectionAPI(t *testing.T) {
	e := newEnv(t, `<p id=p>hello <b>bold</b> world</p><p id=q>other</p>`)
	check(t, e,
		`var s = getSelection(), p = document.getElementById('p'); s === document.getSelection()`, "true",
		`s.type + ':' + s.anchorNode + ':' + s.direction`, "None:null:none",
		`s.setBaseAndExtent(p.lastChild, 3, p.firstChild, 2); s.toString() + ':' + s.direction + ':' + s.anchorOffset + ':' + s.focusOffset`, "llo bold wo:backward:3:2",
		`var r = s.getRangeAt(0); r.startContainer === p.firstChild && r.endOffset === 3`, "true",
		`s.containsNode(p.childNodes[1]) + ':' + s.containsNode(document.getElementById('q')) + ':' + s.containsNode(p, true)`, "true:false:true",
		`s.collapseToEnd(); s.type + ':' + s.isCollapsed + ':' + s.focusOffset`, "Caret:true:3",
		`s.extend(p.lastChild, 6); s.toString()`, "rld",
		`s.collapse(p, 0); s.extend(document.getElementById('q'), 1); s.toString()`, "hello bold worldother",
		`var r2 = document.createRange(); r2.selectNodeContents(document.getElementById('q')); s.removeAllRanges(); s.addRange(r2); s.getRangeAt(0) === r2`, "true",
		`r2.setStart(r2.startContainer.firstChild, 2); s.toString()`, "her",
		`try { s.getRangeAt(1); 'no' } catch (e) { e.name }`, "IndexSizeError",
		`s.removeRange(r2); s.rangeCount`, "0",
		`try { s.collapseToStart(); 'no' } catch (e) { e.name }`, "InvalidStateError",
	)
}
