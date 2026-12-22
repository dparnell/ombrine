package text

import (
	"strings"
	"testing"
)

func latinParagraph(n int) string {
	words := strings.Fields("The quick brown fox jumps over the lazy dog while affluent officials find waffles AVATAR Typography kerning ligatures office flow")
	var sb strings.Builder
	for i := 0; sb.Len() < n; i++ {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(words[i%len(words)])
	}
	return sb.String()[:n]
}

// BenchmarkShapeLatin10k shapes a 10,000-character Latin paragraph.
func BenchmarkShapeLatin10k(b *testing.B) {
	db := NewFontDB()
	f := db.Match([]string{"DejaVu Sans", "sans-serif"}, 400, StyleNormal, 100)
	s := latinParagraph(10000)
	Shape(f, 16, s, ShapeOptions{})
	b.SetBytes(int64(len(s)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Shape(f, 16, s, ShapeOptions{})
	}
}
