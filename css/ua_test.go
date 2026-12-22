package css

import "testing"

func walkRules(rules []Rule, f func(r Rule)) {
	for _, r := range rules {
		f(r)
		switch x := r.(type) {
		case *StyleRule:
			walkRules(x.Rules, f)
		case *MediaRule:
			walkRules(x.Rules, f)
		case *SupportsRule:
			walkRules(x.Rules, f)
		case *LayerBlockRule:
			walkRules(x.Rules, f)
		}
	}
}

// Every declaration and selector of the built-in UA sheets must be valid.
func TestUAStylesheetValid(t *testing.T) {
	for _, s := range []*Stylesheet{DefaultUAStylesheet(), QuirksUAStylesheet()} {
		if s.Errors != 0 {
			t.Errorf("UA sheet parse errors: %d", s.Errors)
		}
		walkRules(s.Rules, func(r Rule) {
			sr, ok := r.(*StyleRule)
			if !ok {
				return
			}
			if len(sr.Selectors) == 0 {
				t.Errorf("invalid selector: %s", sr.SelectorText)
			}
			for i := range sr.Decls {
				d := &sr.Decls[i]
				d.compile()
				if d.valid != 1 {
					t.Errorf("invalid UA declaration in %q: %s", sr.SelectorText, d.String())
				}
			}
		})
	}
}
