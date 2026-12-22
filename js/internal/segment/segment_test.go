package segment

import (
	"reflect"
	"strings"
	"testing"
)

func split(s string, b []int) []string {
	var out []string
	for i := 1; i < len(b); i++ {
		out = append(out, s[b[i-1]:b[i]])
	}
	return out
}

func TestSentences(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"Hello there. How are you? Fine.", []string{"Hello there. ", "How are you? ", "Fine."}},
		{"Pi is 3.14 roughly. Yes.", []string{"Pi is 3.14 roughly. ", "Yes."}},
		{"He said \"Stop.\" Then left.", []string{"He said \"Stop.\" ", "Then left."}},
		{"etc. and more", []string{"etc. and more"}},
		{"Line one\nLine two", []string{"Line one\n", "Line two"}},
		{"日本語です。次の文。", []string{"日本語です。", "次の文。"}},
	}
	for _, c := range cases {
		got := split(c.in, SentenceBoundaries(c.in))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q want %q", c.in, got, c.want)
		}
	}
}

func TestWordsAndGraphemes(t *testing.T) {
	s := "Hello, wörld! e\u0301👍🏽"
	words := split(s, WordBoundaries(s))
	if strings.Join(words, "|") != "Hello|,| |wörld|!| |e\u0301|👍🏽" {
		t.Errorf("words %q", words)
	}
	if n := GraphemeCount("e\u0301👨\u200d👩\u200d👧x"); n != 3 {
		t.Errorf("graphemes %d", n)
	}
}
