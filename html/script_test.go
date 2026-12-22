package html

import (
	"regexp"
	"strings"
	"testing"

	"browser/dom"
)

// fakeScripts is a tiny stand-in for a JS engine, enough to run the
// html5lib scripted_* tests and the document.write tests below.
var writeCall = regexp.MustCompile(`^document\.write\((.*)\);?$`)

func evalStringConcat(expr string) (string, bool) {
	var sb strings.Builder
	expr = strings.TrimSpace(expr)
	for expr != "" {
		q := expr[0]
		if q != '"' && q != '\'' {
			return "", false
		}
		end := strings.IndexByte(expr[1:], q)
		if end < 0 {
			return "", false
		}
		sb.WriteString(expr[1 : 1+end])
		expr = strings.TrimSpace(expr[2+end:])
		if expr == "" {
			break
		}
		if expr[0] != '+' {
			return "", false
		}
		expr = strings.TrimSpace(expr[1:])
	}
	return sb.String(), true
}

func fakeScriptRunner(pp **Parser) func(*dom.Node) {
	return func(script *dom.Node) {
		p := *pp
		doc := p.Document()
		src := strings.TrimSpace(script.TextContent())
		if m := writeCall.FindStringSubmatch(src); m != nil {
			if s, ok := evalStringConcat(m[1]); ok {
				p.DocumentWrite(s)
			}
			return
		}
		switch src {
		case `document.getElementById("A").id = "B"`:
			if el := doc.GetElementByID("A"); el != nil {
				el.SetID("B")
			}
		case `document.getElementsByTagName("font")[2].setAttribute("size", "5");`:
			fonts := doc.GetElementsByTagName("font")
			if len(fonts) > 2 {
				fonts[2].SetAttribute("size", "5")
			}
		case `var t=document.querySelector('table');document.documentElement.remove();document.appendChild(t)`:
			t := doc.GetElementsByTagName("table")
			doc.DocumentElement().Remove()
			if len(t) > 0 {
				doc.AppendChild(t[0])
			}
		}
	}
}

func TestDocumentWrite(t *testing.T) {
	cases := []struct{ in, want string }{
		{`1<script>document.write("2")</script>3`,
			`<html><head></head><body>1<script>document.write("2")</script>23</body></html>`},
		{`<script>document.write("<p>a")</script><p>b`,
			`<html><head><script>document.write("<p>a")</script></head><body><p>a</p><p>b</p></body></html>`},
		{`<script>document.write("<scr" + "ipt>document.write('x')</scr" + "ipt>y")</script>z`,
			`<html><head><script>document.write("<scr" + "ipt>document.write('x')</scr" + "ipt>y")</script><script>document.write('x')</script></head><body>xyz</body></html>`},
		{`<table><script>document.write("<tr><td>c")</script></table>`,
			`<html><head></head><body><table><script>document.write("<tr><td>c")</script><tbody><tr><td>c</td></tr></tbody></table></body></html>`},
	}
	for _, c := range cases {
		var p *Parser
		p = NewParser(ParseOptions{ScriptingEnabled: true, OnScript: fakeScriptRunner(&p)})
		p.Write(c.in)
		p.Close()
		if got := Serialize(&p.Document().Node); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.in, got, c.want)
		}
	}
}

func TestDocumentWriteInfiniteRecursionBounded(t *testing.T) {
	var p *Parser
	n := 0
	p = NewParser(ParseOptions{ScriptingEnabled: true, OnScript: func(*dom.Node) {
		n++
		if n < 10000 {
			p.DocumentWrite("<script>x</script>")
		}
	}})
	p.Write("<script>x</script>")
	p.Close()
	if p.Document().Body() == nil && p.Document().Head() == nil {
		t.Fatal("no document")
	}
}

func TestOnScriptOrderAndFlags(t *testing.T) {
	var seen []string
	doc := ParseString(`<script>a</script><div><script>b</script></div><svg><script>c</script></svg>`, ParseOptions{
		ScriptingEnabled: true,
		OnScript: func(s *dom.Node) {
			if !s.ParserInserted() {
				t.Error("script not marked parser-inserted")
			}
			if s.Parent == nil {
				t.Error("script not in tree when run")
			}
			seen = append(seen, s.TextContent())
		},
	})
	if strings.Join(seen, ",") != "a,b,c" {
		t.Fatalf("scripts seen %v", seen)
	}
	if doc.ReadyState != "interactive" {
		t.Errorf("readyState %q", doc.ReadyState)
	}
	// fragment parsing never runs scripts and marks them already started
	nodes := ParseFragmentString("<script>x</script>", doc.Body(), ParseOptions{OnScript: func(*dom.Node) { t.Error("script ran in fragment") }})
	if len(nodes) != 1 || !nodes[0].ScriptAlreadyStarted() {
		t.Error("fragment script should be already started")
	}
}

func TestIncrementalDOMDuringParse(t *testing.T) {
	// The DOM built so far is visible to scripts.
	var titles []string
	var p *Parser
	p = NewParser(ParseOptions{ScriptingEnabled: true, OnScript: func(*dom.Node) {
		titles = append(titles, p.Document().Title())
	}})
	p.Write("<title>One</title><script></script>")
	p.Write("<body><script></script>")
	p.Close()
	if strings.Join(titles, ",") != "One,One" {
		t.Fatalf("%v", titles)
	}
}
