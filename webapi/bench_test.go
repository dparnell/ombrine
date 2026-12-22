package webapi_test

import (
	"testing"
	"time"
)

func TestPerfSanity(t *testing.T) {
	start := time.Now()
	e := newEnv(t, `<div id=root></div>`)
	created := time.Since(start)
	start = time.Now()
	e.Run(`
	var root = document.getElementById('root');
	for (var i = 0; i < 5000; i++) {
		var d = document.createElement('div');
		d.className = 'item i' + i;
		d.setAttribute('data-i', i);
		d.textContent = 'item ' + i;
		d.style.color = 'red';
		root.appendChild(d);
	}
	var n = document.querySelectorAll('.item').length;
	var s = 0; for (var j = 0; j < root.children.length; j++) s += root.children[j].dataset.i.length;
	root.innerHTML = root.innerHTML;
	`)
	ran := time.Since(start)
	t.Logf("window creation %v, dom script %v", created, ran)
	e.Expect(`document.querySelectorAll('.item').length`, "5000")
	if ran > 5*time.Second {
		t.Errorf("too slow: %v", ran)
	}
}
