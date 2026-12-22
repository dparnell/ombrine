package regexp

import "testing"

func TestMatchStringAndAccessors(t *testing.T) {
	re := MustCompile(`^h(?:el)+lo$`, "im")
	if !re.MatchString("x\nHELlo") || re.MatchString("helo") {
		t.Error("MatchString")
	}
	if f := re.Flags(); !f.IgnoreCase || !f.Multiline || f.Global {
		t.Errorf("Flags = %+v", f)
	}
	if ToString(FromString("a\U0001F600b")) != "a\U0001F600b" || len(FromString("\U0001F600")) != 2 {
		t.Error("UTF-16 helpers")
	}
	if got := ToString(js(`\ud800x`)); got != "\uFFFDx" {
		t.Errorf("lone surrogate ToString = %q", got)
	}
}
