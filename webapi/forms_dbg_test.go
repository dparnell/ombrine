package webapi_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"browser/webapi"
	"browser/webapi/webapitest"
)

// formsSubmitHost records POST submissions.
type formsSubmitHost struct {
	*webapitest.Host
	subs []webapi.FormSubmission
}

func (h *formsSubmitHost) SubmitForm(s webapi.FormSubmission) { h.subs = append(h.subs, s) }

func TestFormsPOSTSubmitter(t *testing.T) {
	e := webapitest.New(t, `<!doctype html><form id=f method=post action="/p" enctype="multipart/form-data">
<input type=hidden name="a b" value="x&#10;y"><input type=file name=up><textarea name=t>q</textarea></form>`)
	h := &formsSubmitHost{Host: e.Host}
	w := webapi.NewWindow(h, webapi.Options{})
	if _, err := w.Eval(`document.getElementById('f').submit(); document.getElementById('f').enctype = 'text/plain'; 0`); err != nil {
		t.Fatal(err)
	}
	e.RunTasks()
	if len(h.subs) != 1 {
		t.Fatalf("submissions: %d", len(h.subs))
	}
	s := h.subs[0]
	if s.Action != "http://example.test/p" || s.Enctype != "multipart/form-data" || !strings.HasPrefix(s.ContentType, "multipart/form-data; boundary=") {
		t.Errorf("submission: %+v", s)
	}
	body := string(s.Body)
	for _, want := range []string{`name="a b"` + "\r\n\r\nx\r\ny\r\n", `name="up"; filename=""` + "\r\nContent-Type: application/octet-stream\r\n\r\n\r\n", `name="t"` + "\r\n\r\nq\r\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("multipart body lacks %q:\n%s", want, body)
		}
	}
	if _, err := w.Eval(`document.getElementById('f').submit(); 0`); err != nil {
		t.Fatal(err)
	}
	e.RunTasks()
	if len(h.subs) != 2 || string(h.subs[1].Body) != "a b=x\r\ny\r\nup=\r\nt=q\r\n" {
		t.Errorf("text/plain submission: %q", h.subs[len(h.subs)-1].Body)
	}
}

func TestFormsFormDataEventAndImplicit(t *testing.T) {
	e := formsEnv(t, `<!doctype html><form id=f action="/s"><input id=q name=q value=1><input type=range name=r max=500 value=400></form>
<form id=g action="/t"><input id=a name=a value=x><input id=b name=b value=y><input type=submit id=gs name=go value=1></form>`)
	e.Run(`f.addEventListener('formdata', function(ev){ ev.formData.append('extra', 'v w'); ev.formData.delete('q') })`)
	e.Run(`f.requestSubmit()`)
	e.RunTasks()
	if len(e.Navigations) != 1 || e.Navigations[0].URL != "http://example.test/s?r=400&extra=v+w" {
		t.Fatalf("navigations: %v", e.Navigations)
	}
	// Implicit submission with a single field and no submit button.
	q := e.W.NodeOf(e.Eval(`q`))
	e.W.ImplicitSubmission(q)
	e.RunTasks()
	if len(e.Navigations) != 2 {
		t.Fatalf("implicit submission: %v", e.Navigations)
	}
	// Implicit submission clicks the default button.
	e.Run(`var clicked = 0; gs.addEventListener('click', function(){ clicked++ })`)
	e.W.ImplicitSubmission(e.W.NodeOf(e.Eval(`a`)))
	e.RunTasks()
	e.Expect(`clicked`, "1")
	if len(e.Navigations) != 3 || e.Navigations[2].URL != "http://example.test/t?a=x&b=y&go=1" {
		t.Fatalf("default button submission: %v", e.Navigations)
	}
}

func TestFormsLargeForm(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<!doctype html><form id=f>`)
	for i := 0; i < 2000; i++ {
		b.WriteString(`<input name=n` + strconv.Itoa(i) + ` value=v>`)
	}
	b.WriteString(`</form>`)
	e := formsEnv(t, b.String())
	start := time.Now()
	e.Expect(`var s = 0; for (var i = 0; i < f.elements.length; i++) { s += f.elements[i].value.length + f['n' + i].value.length } s`, "4000")
	e.Expect(`for (var i = 0; i < f.elements.length; i++) { f.elements[i].value = 'xy'; f['n' + i].checked = false } f.elements[1999].value`, "xy")
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("large form access took %v", d)
	}
	t.Logf("large form: %v", time.Since(start))
}
