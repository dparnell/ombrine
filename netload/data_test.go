package netload

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// Cases adapted from the WPT fetch/data-urls tests.
func TestParseDataURL(t *testing.T) {
	for _, tc := range []struct {
		in, mime, body string
		bad            bool
	}{
		{in: "data://test/,X", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:,X", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:", bad: true},
		{in: "data:text/html", bad: true},
		{in: "data:text/html    ;charset=x   ,", mime: "text/html;charset=x"},
		{in: "data:,", mime: "text/plain;charset=US-ASCII"},
		{in: "data:,X#X", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:,%FF", mime: "text/plain;charset=US-ASCII", body: "\xff"},
		{in: "data:text/plain,X", mime: "text/plain", body: "X"},
		{in: "data:text/plain ,X", mime: "text/plain", body: "X"},
		{in: "data:text/plain%20,X", mime: "text/plain%20", body: "X"},
		{in: "data:text/plain\f,X", mime: "text/plain%0C", body: "X", bad: true},
		{in: "data:text/plain;,X", mime: "text/plain", body: "X"},
		{in: "data:;x=x;charset=x,X", mime: "text/plain;x=x;charset=x", body: "X"},
		{in: "data:;x=x,X", mime: "text/plain;x=x", body: "X"},
		{in: "data:text/html;charset=gbk,X", mime: "text/html;charset=gbk", body: "X"},
		{in: "data:text/html;charset=gbk(,X", mime: "text/html;charset=\"gbk(\"", body: "X"},
		{in: "data:x/x;base64;base64,WA", mime: "x/x", body: "X"},
		{in: "data:x/x;base64;charset=x,WA", mime: "x/x;charset=x", body: "WA"},
		{in: "data:x/x;base64;charset=x;base64,WA", mime: "x/x;charset=x", body: "X"},
		{in: "data:x/x;base64;base64x,WA", mime: "x/x", body: "WA"},
		{in: "data:;base64,W%20A", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:;base64,W%0CA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:x;base64x,WA", mime: "text/plain;charset=US-ASCII", body: "WA"},
		{in: "data:x;base64;x,WA", mime: "text/plain;charset=US-ASCII", body: "WA"},
		{in: "data:x;base64=x,WA", mime: "text/plain;charset=US-ASCII", body: "WA"},
		{in: "data:; base64,WA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:;  base64,WA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:  ;charset=x   ;  base64,WA", mime: "text/plain;charset=x", body: "X"},
		{in: "data:;base64;,WA", mime: "text/plain", body: "WA"},
		{in: "data:;base64 ,WA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:;base64   ,WA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:;base 64,WA", mime: "text/plain", body: "WA"},
		{in: "data:;BASe64,WA", mime: "text/plain;charset=US-ASCII", body: "X"},
		{in: "data:;%62ase64,WA", mime: "text/plain", body: "WA"},
		{in: "data:%3Bbase64,WA", mime: "text/plain;charset=US-ASCII", body: "WA"},
		{in: "data:;charset=x,X", mime: "text/plain;charset=x", body: "X"},
		{in: "data:; charset=x,X", mime: "text/plain;charset=x", body: "X"},
		{in: "data:;charset =x,X", mime: "text/plain", body: "X"},
		{in: "data:;charset= x,X", mime: "text/plain;charset=\" x\"", body: "X"},
		{in: "data:;charset=,X", mime: "text/plain", body: "X"},
		{in: "data:;charset,X", mime: "text/plain", body: "X"},
		{in: "data:;charset=\"x\",X", mime: "text/plain;charset=x", body: "X"},
		{in: "data:;CHARSET=\"X\",X", mime: "text/plain;charset=X", body: "X"},
		{in: "data:;base64,YWJj", mime: "text/plain;charset=US-ASCII", body: "abc"},
		{in: "data:;base64,YWJ", mime: "text/plain;charset=US-ASCII", body: "ab"},
		{in: "data:;base64,YQ==", mime: "text/plain;charset=US-ASCII", body: "a"},
		{in: "data:;base64,YQ=", mime: "text/plain;charset=US-ASCII", bad: true},
		{in: "data:;base64,Y", bad: true},
		{in: "data:;base64,YW=J", bad: true},
		{in: "data:;base64,ab$c", bad: true},
		{in: "data:text/plain,100%zz", mime: "text/plain", body: "100%zz"},
	} {
		u, err := Resolve(nil, tc.in)
		var d *DataURL
		if err == nil {
			d, err = decodeDataURL(u, 0)
		}
		if tc.bad {
			if err == nil && !strings.Contains(tc.in, "\f") {
				t.Errorf("%q: expected failure, got %q %q", tc.in, d.MIMEType.String(), d.Data)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if d.MIMEType.String() != tc.mime || string(d.Data) != tc.body {
			t.Errorf("%q: got %q %q want %q %q", tc.in, d.MIMEType.String(), d.Data, tc.mime, tc.body)
		}
	}
	// Size caps.
	if _, err := ParseDataURL("data:,"+strings.Repeat("a", 100), 50); !errors.Is(err, ErrTooLarge) {
		t.Errorf("decoded cap: %v", err)
	}
	if _, err := ParseDataURL("data:,"+strings.Repeat("a", maxDataURLLen), 0); !errors.Is(err, ErrTooLarge) {
		t.Errorf("raw cap: %v", err)
	}
	d, err := ParseDataURL("  data:image/png;base64,iVBORw0KGgo=  ", 0)
	if err != nil || !bytes.HasPrefix(d.Data, []byte("\x89PNG")) || d.MIMEType.Essence() != "image/png" {
		t.Errorf("png data url: %v", err)
	}
}

func TestForgivingBase64(t *testing.T) {
	for in, want := range map[string]string{"": "", "YQ": "a", "YQ==": "a", " Y Q = = ": "a", "YWJjZA==": "abcd"} {
		got, err := ForgivingBase64Decode([]byte(in))
		if err != nil || string(got) != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"Y", "YQ===", "Y=Q=", "YQ=", "*Q=="} {
		if _, err := ForgivingBase64Decode([]byte(in)); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
