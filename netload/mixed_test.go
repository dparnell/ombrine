package netload

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestMixedContentPolicy(t *testing.T) {
	https, http_ := mustURL(t, "https://page.test/doc"), mustURL(t, "http://page.test/doc")
	for _, tc := range []struct {
		ini, top string
		dest     Destination
		target   string
		want     MixedContentAction
	}{
		{"https://page.test/", "", DestScript, "http://cdn.test/a.js", MixedContentBlock},
		{"https://page.test/", "", DestStyle, "http://cdn.test/a.css", MixedContentBlock},
		{"https://page.test/", "", DestIframe, "http://other.test/", MixedContentBlock},
		{"https://page.test/", "", DestEmpty, "http://api.test/x", MixedContentBlock},
		{"https://page.test/", "", DestFont, "http://cdn.test/f.woff2", MixedContentBlock},
		{"https://page.test/", "", DestObject, "http://cdn.test/x", MixedContentBlock},
		{"https://page.test/", "", DestImage, "http://img.test/a.png", MixedContentUpgrade},
		{"https://page.test/", "", DestMedia, "http://img.test/a.mp4", MixedContentUpgrade},
		{"https://page.test/", "", DestScript, "https://cdn.test/a.js", MixedContentAllow},
		{"https://page.test/", "", DestScript, "http://localhost:8080/a.js", MixedContentAllow},
		{"https://page.test/", "", DestScript, "http://127.0.0.1/a.js", MixedContentAllow},
		{"https://page.test/", "", DestImage, "data:image/png,x", MixedContentAllow},
		{"https://page.test/", "", DestDocument, "http://other.test/", MixedContentAllow},
		{"http://page.test/", "", DestScript, "http://cdn.test/a.js", MixedContentAllow},
		{"", "", DestScript, "http://cdn.test/a.js", MixedContentAllow},
		// about:blank / srcdoc / data: frames in an https page.
		{"about:blank", "https://page.test/", DestScript, "http://cdn.test/a.js", MixedContentBlock},
		{"data:text/html,x", "https://page.test/", DestEmpty, "http://cdn.test/", MixedContentBlock},
		// blob: documents have their creator's origin.
		{"blob:https://page.test/1234", "", DestScript, "http://cdn.test/a.js", MixedContentBlock},
		// An https frame in an http page restricts its own requests.
		{"https://frame.test/", "http://page.test/", DestScript, "http://cdn.test/a.js", MixedContentBlock},
		// file: pages are not https.
		{"file:///tmp/a.html", "", DestScript, "http://cdn.test/a.js", MixedContentAllow},
	} {
		req := &Request{Dest: tc.dest}
		if tc.ini != "" {
			req.Initiator = mustURL(t, tc.ini)
		}
		if tc.top != "" {
			req.TopLevel = mustURL(t, tc.top)
		}
		if got := MixedContentPolicy(req, mustURL(t, tc.target)); got != tc.want {
			t.Errorf("%s (top %s) %v -> %s: %v, want %v", tc.ini, tc.top, tc.dest, tc.target, got, tc.want)
		}
	}
	if !ProhibitsMixedContent(https, nil) || ProhibitsMixedContent(http_, nil) || ProhibitsMixedContent(nil, nil) {
		t.Error("ProhibitsMixedContent")
	}
}

func TestMixedContentLoader(t *testing.T) {
	var plainHits atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			plainHits.Add(1)
			w.Write([]byte("plain"))
			return
		}
		switch r.URL.Path {
		case "/to-http":
			http.Redirect(w, r, "http://"+r.Host+"/target", http.StatusFound)
			return
		}
		w.Write([]byte("secure"))
	})
	l, plain, _ := dualLoader(t, h, true, "page.test", "cdn.test", "img.test")
	l.HSTS = nil
	page := mustURL(t, "https://page.test/index.html")
	fetch := func(u string, dest Destination) (*Response, error) {
		return l.Fetch(context.Background(), Request{URL: mustURL(t, u), Dest: dest, Initiator: page})
	}
	for _, dest := range []Destination{DestScript, DestStyle, DestIframe, DestEmpty, DestFont} {
		if _, err := fetch("http://cdn.test/x", dest); !errors.Is(err, ErrMixedContent) {
			t.Errorf("%v over http from https page: %v", dest, err)
		}
		// Redirect hop to http is checked too.
		if _, err := fetch("https://cdn.test/to-http", dest); !errors.Is(err, ErrMixedContent) {
			t.Errorf("%v redirected to http: %v", dest, err)
		}
	}
	if n := plainHits.Load(); n != 0 {
		t.Errorf("blocked requests reached the network %d times", n)
	}
	// Images are upgraded (directly and after a redirect).
	for _, u := range []string{"http://img.test/a.png", "https://img.test/to-http"} {
		resp, err := fetch(u, DestImage)
		if err != nil || string(resp.Body) != "secure" || resp.URL.Scheme != "https" {
			t.Errorf("image %s: %v %+v", u, err, resp)
		}
	}
	// Loopback http and top-level navigations are fine.
	if resp, err := fetch(plain.URL+"/local.js", DestScript); err != nil || string(resp.Body) != "plain" {
		t.Errorf("loopback script: %v", err)
	}
	if resp, err := fetch("http://cdn.test/nav", DestDocument); err != nil || string(resp.Body) != "plain" {
		t.Errorf("navigation: %v", err)
	}
	// Opt-out.
	l2, _, _ := dualLoader(t, h, true, "cdn.test")
	l2.AllowMixedContent = true
	if resp, err := l2.Fetch(context.Background(), Request{URL: mustURL(t, "http://cdn.test/x"), Dest: DestScript, Initiator: page}); err != nil || string(resp.Body) != "plain" {
		t.Errorf("AllowMixedContent: %v", err)
	}
}
