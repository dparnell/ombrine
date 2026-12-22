package engine

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"browser/dom"
)

// ddgFixture is a trimmed copy of DuckDuckGo's HTML result page markup,
// with hostile content mixed in.
const ddgFixture = `<!DOCTYPE html><html><head><title>q at DuckDuckGo</title>
<script>alert("ddg script")</script></head><body>
<div class="serp__results"><div id="links" class="results">
<div class="result results_links results_links_deep result--ad">
  <div class="links_main links_deep result__body"><h2 class="result__title">
  <a rel="nofollow" class="result__a" href="https://duckduckgo.com/y.js?ad_provider=x&amp;u3=https%3A%2F%2Fads.example">Buy now</a></h2>
  <a class="result__snippet" href="#">An ad</a></div></div>
<div class="result results_links results_links_deep web-result ">
  <div class="links_main links_deep result__body">
    <h2 class="result__title">
      <a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fdoc%2F%3Fa%3D1%26b%3D2&amp;rut=abc">The <b>Go</b> Programming Language</a>
    </h2>
    <div class="result__extras"><div class="result__extras__url">
      <a class="result__url" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fdoc%2F">go.dev/doc</a></div></div>
    <a class="result__snippet" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fdoc%2F">Documentation for <b>Go</b> &lt;script&gt;alert(1)&lt;/script&gt; and more.</a>
  </div></div>
<div class="result results_links web-result">
  <div class="result__body"><h2 class="result__title">
    <a class="result__a" href="/l/?uddg=javascript%3Aalert(1)">Evil <img src=x onerror=alert(1)> title</a></h2>
    <a class="result__snippet">should be dropped: javascript target</a></div></div>
<div class="result results_links web-result">
  <div class="result__body"><h2 class="result__title">
    <a class="result__a" href="https://example.org/direct">Direct "quoted" &amp; link</a></h2>
    <a class="result__snippet">Plain <i>snippet</i> with onmouseover="x"</a></div></div>
<div class="result results_links web-result">
  <div class="result__body"><h2 class="result__title">
    <a class="result__a" href="file:///etc/passwd">Local file</a></h2></div></div>
<div class="result results_links web-result">
  <div class="result__body"><h2 class="result__title">
    <a class="result__a" href="//duckduckgo.com/l/?uddg=data%3Atext%2Fhtml%2Cx">Data</a></h2></div></div>
</div>
<div class="nav-link"><form action="/html/" method="post">
<input type="submit" class="btn btn--alt" value="Next" />
<input type="hidden" name="q" value="go" /><input type="hidden" name="s" value="30" />
<input type="hidden" name="dc" value="31" /></form></div>
</div></body></html>`

func TestParseDDGResults(t *testing.T) {
	base, _ := url.Parse("https://html.duckduckgo.com/html/?q=go")
	res, more := ParseDDGResults(ddgFixture, base)
	if len(res) != 2 {
		t.Fatalf("got %d results: %+v", len(res), res)
	}
	r := res[0]
	if r.URL != "https://go.dev/doc/?a=1&b=2" {
		t.Errorf("uddg not unwrapped: %q", r.URL)
	}
	if r.Title != "The Go Programming Language" || r.Display != "go.dev/doc" {
		t.Errorf("title/display: %+v", r)
	}
	if !strings.Contains(r.Snippet, "<script>alert(1)</script>") {
		t.Errorf("snippet text: %q", r.Snippet)
	}
	if res[1].URL != "https://example.org/direct" || res[1].Title != `Direct "quoted" & link` {
		t.Errorf("second result: %+v", res[1])
	}
	if more != "30" {
		t.Errorf("next offset %q", more)
	}
}

func TestUnwrapDDGLink(t *testing.T) {
	base, _ := url.Parse("https://html.duckduckgo.com/html/")
	cases := map[string]string{
		"//duckduckgo.com/l/?uddg=https%3A%2F%2Fa.example%2Fx":     "https://a.example/x",
		"https://duckduckgo.com/l/?uddg=http%3A%2F%2Fb.example%2F": "http://b.example/",
		"/l/?uddg=https%3A%2F%2Fc.example":                         "https://c.example/",
		"/l/?uddg=javascript%3Aalert(1)":                           "",
		"/l/?uddg=file%3A%2F%2F%2Fetc%2Fpasswd":                    "",
		"/l/?x=1":                                                  "",
		"javascript:alert(1)":                                      "",
		"https://user:pw@d.example/":                               "https://d.example/",
		"https://e.example/p?q=1#f":                                "https://e.example/p?q=1#f",
		"":                                                         "",
	}
	for in, want := range cases {
		if got := unwrapDDGLink(base, in); got != want {
			t.Errorf("unwrap(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchPageEscaping(t *testing.T) {
	out := searchPageHTML(`"><script>alert(1)</script>`, []SearchResult{{
		Title: `<img src=x onerror=alert(1)>`, URL: `https://a.example/"onmouseover="x`,
		Display: "<b>a</b>", Snippet: `</div><script>evil()</script>`,
	}}, "30", "")
	if strings.Contains(out, "<script") || strings.Contains(out, "<img") || strings.Contains(out, "<b>a") {
		t.Errorf("unescaped content in search page:\n%s", out)
	}
	if strings.Contains(out, `"onmouseover`) {
		t.Errorf("attribute injection:\n%s", out)
	}
	if !strings.Contains(out, `href="about:search?q=%22%3E%3Cscript%3Ealert%281%29%3C%2Fscript%3E&amp;s=30"`) {
		t.Errorf("more link missing:\n%s", out)
	}
	// a non-http(s) URL that slipped through is neutralized by html/template
	out = searchPageHTML("x", []SearchResult{{Title: "t", URL: "javascript:alert(1)"}}, "", "")
	if strings.Contains(out, "javascript:") {
		t.Errorf("javascript: URL in page")
	}
}

func TestAboutSearchEndToEnd(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.URL.RawQuery)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(ddgFixture))
	}))
	defer srv.Close()
	old := SearchEndpoint
	SearchEndpoint = srv.URL + "/html/"
	defer func() { SearchEndpoint = old }()

	tp := newTestPage(t, true)
	tp.load(SearchURL("go lang"))
	tp.do(func(d *Doc) {
		if !strings.HasPrefix(d.URL(), "about:search?q=go+lang") {
			t.Errorf("url %q", d.URL())
		}
		doc := d.Document()
		if n := countElements(doc, "script"); n != 0 {
			t.Errorf("result page has %d scripts", n)
		}
		if n := countElements(doc, "img"); n != 0 {
			t.Errorf("result page has %d images", n)
		}
		var links []string
		doc.Walk(func(n *dom.Node) bool {
			if n.LocalName == "a" {
				links = append(links, n.GetAttr("href"))
			}
			return true
		})
		want := []string{"https://go.dev/doc/?a=1&b=2", "https://example.org/direct"}
		for _, w := range want {
			found := false
			for _, l := range links {
				found = found || l == w
			}
			if !found {
				t.Errorf("link %q missing in %v", w, links)
			}
		}
		for _, l := range links {
			if !strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "about:search?") {
				t.Errorf("unexpected link %q", l)
			}
		}
		if !strings.Contains(doc.Title(), "go lang") {
			t.Errorf("title %q", doc.Title())
		}
	})
	mu.Lock()
	if len(got) != 1 || !strings.Contains(got[0], "q=go+lang") {
		t.Errorf("endpoint requests %v", got)
	}
	mu.Unlock()
	// the result page's own search form and "More results" link work
	tp.click("more")
	tp.waitFor("page 2", func(d *Doc) bool { return strings.Contains(d.URL(), "s=30") && d.Loaded() })
	mu.Lock()
	if len(got) != 2 || !strings.Contains(got[1], "s=30") {
		t.Errorf("endpoint requests %v", got)
	}
	mu.Unlock()
}

func TestAboutSearchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	defer srv.Close()
	old := SearchEndpoint
	SearchEndpoint = srv.URL + "/html/"
	defer func() { SearchEndpoint = old }()
	tp := newTestPage(t, false)
	tp.load(SearchURL("x"))
	tp.do(func(d *Doc) {
		txt := d.Document().Body().TextContent()
		if !strings.Contains(txt, "Search failed") || !strings.Contains(txt, "403") {
			t.Errorf("error page text %q", txt)
		}
	})
}
