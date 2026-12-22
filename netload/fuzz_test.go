package netload

import (
	"net/url"
	"testing"
	"unicode/utf8"
)

func FuzzDataURL(f *testing.F) {
	for _, s := range []string{"data:,X", "data:text/html;base64,PHA+", "data:;charset=\"x\",%FF", "data:x/x;base64;charset=x;base64,WA", "data:#", "data:%"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDataURL(s, 1<<20)
		if err == nil {
			if len(d.Data) > 1<<20 {
				t.Fatal("cap exceeded")
			}
			_ = d.MIMEType.String()
		}
		if u, err := Resolve(nil, s); err == nil && u.Scheme == "data" {
			decodeDataURL(u, 1<<20)
		}
	})
}

func FuzzDecodeHTML(f *testing.F) {
	f.Add([]byte("<meta charset=koi8-r>\xf0"), "text/html")
	f.Add([]byte("\xff\xfe<\x00"), "")
	f.Add([]byte("<!--<meta http-equiv=content-type content='charset=\"big5'>"), "text/html; charset=\"")
	f.Add([]byte("<meta content=\"charset=x-user-defined\" http-equiv=content-type>"), "")
	f.Fuzz(func(t *testing.T, body []byte, ct string) {
		s, err := DecodeHTML(body, ct)
		if err == nil && !utf8.ValidString(s) {
			t.Fatalf("invalid UTF-8 output for %q", body)
		}
		DecodeCSS(body, ct, ct)
		DecodeText(body, ct)
		SniffMIME(ct, len(body)%2 == 0, body)
	})
}

func FuzzResolve(f *testing.F) {
	for _, s := range []string{"../a?b#c", "http://bücher.de:80/x", "\\\\h\\p", "http:foo", "//[::1]:1/", "file:///C:/x", "%zz"} {
		f.Add(s)
	}
	base, _ := url.Parse("https://example.com/a/b?c#d")
	f.Fuzz(func(t *testing.T, s string) {
		u, err := Resolve(base, s)
		if err == nil {
			_ = u.String()
			Origin(u)
		}
		ParseURL(s)
	})
}

func FuzzMIME(f *testing.F) {
	f.Add(`text/html;charset="a\"b";x=y`)
	f.Fuzz(func(t *testing.T, s string) {
		if m, ok := ParseMIMEType(s); ok {
			// Serialization must round-trip.
			m2, ok2 := ParseMIMEType(m.String())
			if !ok2 || m2.String() != m.String() {
				t.Fatalf("round trip %q -> %q -> %q", s, m.String(), m2.String())
			}
		}
		ExtractMIMEType([]string{s, s})
		CharsetFromContentType(s)
	})
}
