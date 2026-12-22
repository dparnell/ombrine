package x11

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Xauthority address families.
const (
	familyInternet  = 0
	familyInternet6 = 6
	familyLocal     = 256
	familyWild      = 65535
)

type xauthEntry struct {
	family  uint16
	address []byte
	number  string
	name    string
	data    []byte
}

// maxXauthFile bounds how much of an Xauthority file we read.
const maxXauthFile = 1 << 20

// readXauthority parses an Xauthority file. Malformed trailing data ends
// parsing; already parsed entries are returned.
func readXauthority(r io.Reader) ([]xauthEntry, error) {
	br := bufio.NewReader(io.LimitReader(r, maxXauthFile))
	var out []xauthEntry
	readField := func() ([]byte, error) {
		var n uint16
		if err := binary.Read(br, binary.BigEndian, &n); err != nil {
			return nil, err
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			return nil, err
		}
		return b, nil
	}
	for len(out) < 4096 {
		var fam uint16
		if err := binary.Read(br, binary.BigEndian, &fam); err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return out, err
		}
		var e xauthEntry
		e.family = fam
		var err error
		if e.address, err = readField(); err != nil {
			return out, err
		}
		num, err := readField()
		if err != nil {
			return out, err
		}
		e.number = string(num)
		name, err := readField()
		if err != nil {
			return out, err
		}
		e.name = string(name)
		if e.data, err = readField(); err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

// xauthPath returns $XAUTHORITY or ~/.Xauthority.
func xauthPath() string {
	if p := os.Getenv("XAUTHORITY"); p != "" {
		return p
	}
	home := os.Getenv("HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".Xauthority")
}

// findAuth returns the MIT-MAGIC-COOKIE-1 credentials for the display.
// family/addr describe the connection: familyLocal + hostname for unix
// sockets (and loopback TCP), familyInternet(6) + IP bytes for TCP.
func findAuth(entries []xauthEntry, family uint16, addr []byte, display string) (name string, data []byte) {
	// Exact address matches win over wildcard entries.
	var wild *xauthEntry
	for i, e := range entries {
		if e.name != "MIT-MAGIC-COOKIE-1" || (e.number != "" && e.number != display) {
			continue
		}
		if e.family == familyWild {
			if wild == nil {
				wild = &entries[i]
			}
			continue
		}
		if e.family == family && string(e.address) == string(addr) {
			return e.name, e.data
		}
	}
	if wild != nil {
		return wild.name, wild.data
	}
	return "", nil
}

func lookupAuth(family uint16, addr []byte, display string) (string, []byte) {
	p := xauthPath()
	if p == "" {
		return "", nil
	}
	f, err := os.Open(p)
	if err != nil {
		return "", nil
	}
	defer f.Close()
	entries, _ := readXauthority(f)
	return findAuth(entries, family, addr, display)
}
