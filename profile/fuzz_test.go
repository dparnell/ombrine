package profile

import (
	"bufio"
	"bytes"
	"testing"
)

// Corrupt profile files must never crash the browser.
func FuzzDiskHeader(f *testing.F) {
	f.Add([]byte("BGCACHE1\x10\x00\x00\x00{\"key\":\"k\"}"))
	f.Add([]byte("BGCACHE1\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseDiskHeader(bytes.NewReader(b), int64(len(b)))
	})
}

func FuzzJournal(f *testing.F) {
	f.Add([]byte(`{"op":"v","u":"a","ts":1}` + "\n" + `{"op":"t","u":"a","t":"x"}` + "\n{bad\n"))
	f.Add([]byte(`{"op":"d","u":"a"}` + "\n" + `{"op":"c"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		h := &History{}
		r := bufio.NewReaderSize(bytes.NewReader(b), 16)
		for {
			line, err := readLine(r, 1024)
			h.apply(bytes.TrimSpace(line))
			if err != nil {
				break
			}
		}
		h.Search("a", 10)
	})
}
