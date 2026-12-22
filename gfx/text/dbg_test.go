package text

import "testing"

// TestMetricsAt checks scaling of face metrics to pixel sizes.
func TestMetricsAt(t *testing.T) {
	f := goOnlyDB().Match([]string{"Go"}, 400, StyleNormal, 100)
	m := f.Metrics()
	lm := MetricsAt(f, 20)
	if lm.Ascent != m.Ascent*20 || lm.UnderlineThickness != m.UnderlineThickness*20 {
		t.Errorf("MetricsAt %+v", lm)
	}
	if lh := m.LineHeight(); !(lh > 1 && lh < 1.5) {
		t.Errorf("line height %v", lh)
	}
}
