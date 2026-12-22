package engine

import (
	"strconv"
	"strings"
	"testing"
)

func TestWebCSSTransitionsAndAnimations(t *testing.T) {
	s := newServer(t, map[string]string{
		"/a": `<style>
#box { width: 100px; height: 10px; background: red; transition: width 300ms linear; }
#box.wide { width: 300px; }
@keyframes spin { from { opacity: 0 } to { opacity: 1 } }
#anim { animation: spin 200ms linear 2; height: 5px }
</style><div id=box></div><div id=anim></div><script>
var box = document.getElementById('box');
box.addEventListener('transitionend', function(e){ console.log('tend:' + e.propertyName + ':' + (e instanceof TransitionEvent)) });
var a = document.getElementById('anim');
a.addEventListener('animationstart', function(e){ console.log('astart:' + e.animationName) });
a.addEventListener('animationiteration', function(e){ console.log('aiter:' + e.animationName) });
a.addEventListener('animationend', function(e){ console.log('aend:' + e.animationName + ':' + (e instanceof AnimationEvent)) });
requestAnimationFrame(function(){ requestAnimationFrame(function(){
  box.className = 'wide';
  setTimeout(function(){ console.log('mid:' + Math.round(box.getBoundingClientRect().width)) }, 150);
}) });
</script>`,
	})
	tp := newWebPage(t)
	tp.load(s.URL + "/a")
	tp.waitFor("transitionend", func(d *Doc) bool { return tp.logs.has("log tend:width:true") })
	tp.waitFor("animationend", func(d *Doc) bool { return tp.logs.has("log aend:spin:true") })
	if !tp.logs.has("log astart:spin") || !tp.logs.has("log aiter:spin") {
		t.Errorf("missing animation events: %v", tp.logs.get("log "))
	}
	for _, l := range tp.logs.get("log ") {
		if strings.HasPrefix(l, "mid:") {
			w, _ := strconv.Atoi(strings.TrimPrefix(l, "mid:"))
			if w <= 110 || w >= 290 {
				t.Errorf("width mid-transition = %d, want strictly between 100 and 300", w)
			}
			return
		}
	}
	t.Errorf("no mid-transition sample: %v", tp.logs.get("log "))
}
