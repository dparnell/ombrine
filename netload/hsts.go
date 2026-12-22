package netload

import (
	"bufio"
	_ "embed"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HSTS limits.
const (
	// MaxHSTSAge caps a max-age directive (one year, like Chromium).
	MaxHSTSAge = 365 * 24 * time.Hour
	// DefaultMaxHSTSEntries bounds the dynamic HSTS store.
	DefaultMaxHSTSEntries = 10000
	maxSTSHeaderLen       = 1024
)

//go:embed hsts_preload.txt
var hstsPreloadData string

// hstsPreload maps a preloaded host to its include_subdomains flag.
var hstsPreload = parseHSTSPreload(hstsPreloadData)

func parseHSTSPreload(data string) map[string]bool {
	m := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Fields(line)
		host := strings.TrimSuffix(strings.ToLower(f[0]), ".")
		m[host] = len(f) > 1 && f[1] == "include_subdomains"
	}
	return m
}

// IsHSTSPreloaded reports whether host is covered by the built-in preload
// list (as an exact entry or a superdomain with include_subdomains).
func IsHSTSPreloaded(host string) bool {
	host = normalizeHSTSHost(host)
	if host == "" || isIPHost(host) {
		return false
	}
	first := true
	for h := host; h != ""; h = parentDomain(h) {
		if sub, ok := hstsPreload[h]; ok && (first || sub) {
			return true
		}
		first = false
	}
	return false
}

// HSTSEntry is a dynamic (header-learned) HSTS policy (RFC 6797).
type HSTSEntry struct {
	Host              string    `json:"host"`
	IncludeSubdomains bool      `json:"includeSubdomains,omitempty"`
	Expires           time.Time `json:"expires"`
}

// HSTS is an HTTP Strict Transport Security store: the built-in preload
// list plus entries learned from Strict-Transport-Security headers
// received over verified https connections. The zero value is usable.
// It is goroutine-safe.
type HSTS struct {
	// DisablePreload ignores the built-in preload list.
	DisablePreload bool
	// MaxEntries bounds the dynamic entries (default 10000).
	MaxEntries int
	// OnChange, if set, is called (outside internal locks, possibly from
	// several goroutines) after the dynamic entries changed, e.g. to
	// persist them.
	OnChange func()

	mu  sync.Mutex
	dyn map[string]HSTSEntry
	now func() time.Time
}

// NewHSTS returns an empty store using the built-in preload list.
func NewHSTS() *HSTS { return &HSTS{} }

func (h *HSTS) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func normalizeHSTSHost(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if strings.HasPrefix(host, "[") {
		return "" // IPv6 literal
	}
	return host
}

func parentDomain(h string) string {
	if i := strings.IndexByte(h, '.'); i >= 0 {
		return h[i+1:]
	}
	return ""
}

// parseSTS parses a Strict-Transport-Security header value (RFC 6797
// section 6.1). ok is false if the header is invalid and must be ignored.
func parseSTS(v string) (maxAge time.Duration, includeSub, ok bool) {
	if len(v) > maxSTSHeaderLen {
		return 0, false, false
	}
	seen := map[string]bool{}
	haveMaxAge := false
	for _, d := range splitSTSDirectives(v) {
		d = trimHTTPWhitespace(d)
		if d == "" {
			continue
		}
		name, val, hasVal := strings.Cut(d, "=")
		name = strings.ToLower(trimHTTPWhitespace(name))
		if !isToken(name) {
			return 0, false, false
		}
		if seen[name] {
			return 0, false, false // a directive may appear only once
		}
		seen[name] = true
		val = trimHTTPWhitespace(val)
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			val = strings.ReplaceAll(val[1:len(val)-1], `\`, "")
		}
		switch name {
		case "max-age":
			if !hasVal || val == "" || strings.Trim(val, "0123456789") != "" {
				return 0, false, false
			}
			n, err := strconv.ParseUint(val, 10, 64)
			if err != nil || n > uint64(MaxHSTSAge/time.Second) {
				n = uint64(MaxHSTSAge / time.Second)
			}
			maxAge = time.Duration(n) * time.Second
			haveMaxAge = true
		case "includesubdomains":
			if hasVal {
				return 0, false, false
			}
			includeSub = true
		}
	}
	if !haveMaxAge {
		return 0, false, false
	}
	return maxAge, includeSub, true
}

// splitSTSDirectives splits on ';' outside quoted strings.
func splitSTSDirectives(v string) []string {
	var out []string
	start, inQuote := 0, false
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c == '"':
			inQuote = !inQuote
		case c == '\\' && inQuote:
			i++
		case c == ';' && !inQuote:
			out = append(out, v[start:i])
			start = i + 1
		}
	}
	return append(out, v[start:])
}

// ProcessHeader applies Strict-Transport-Security header values received
// in a response from u. Callers must only pass headers of responses that
// arrived over https without certificate errors; values for http URLs and
// IP-address hosts are ignored. Only the first header is considered.
// It reports whether the store changed.
func (h *HSTS) ProcessHeader(u *url.URL, values []string) bool {
	if u == nil || len(values) == 0 || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := normalizeHSTSHost(u.Hostname())
	if host == "" || isIPHost(host) {
		return false
	}
	maxAge, sub, ok := parseSTS(values[0])
	if !ok {
		return false
	}
	now := h.clock()
	h.mu.Lock()
	changed := false
	if maxAge == 0 {
		if _, had := h.dyn[host]; had {
			delete(h.dyn, host)
			changed = true
		}
	} else {
		if h.dyn == nil {
			h.dyn = map[string]HSTSEntry{}
		}
		old, had := h.dyn[host]
		e := HSTSEntry{Host: host, IncludeSubdomains: sub, Expires: now.Add(maxAge)}
		h.dyn[host] = e
		// Refreshing an unchanged policy by less than a minute is not
		// worth a store write.
		changed = !had || old.IncludeSubdomains != sub || e.Expires.Sub(old.Expires) > time.Minute
		h.enforceLimitLocked(now)
	}
	h.mu.Unlock()
	if changed && h.OnChange != nil {
		h.OnChange()
	}
	return changed
}

func (h *HSTS) enforceLimitLocked(now time.Time) {
	limit := h.MaxEntries
	if limit <= 0 {
		limit = DefaultMaxHSTSEntries
	}
	if len(h.dyn) <= limit {
		return
	}
	for k, e := range h.dyn {
		if !e.Expires.After(now) {
			delete(h.dyn, k)
		}
	}
	for len(h.dyn) > limit {
		var victim string
		var soonest time.Time
		for k, e := range h.dyn {
			if victim == "" || e.Expires.Before(soonest) {
				victim, soonest = k, e.Expires
			}
		}
		delete(h.dyn, victim)
	}
}

// ShouldUpgrade reports whether requests to host must use https (RFC 6797
// section 8.2 "Known HSTS Host" matching against the dynamic entries and
// the preload list).
func (h *HSTS) ShouldUpgrade(host string) bool {
	host = normalizeHSTSHost(host)
	if host == "" || isIPHost(host) {
		return false
	}
	if !h.DisablePreload && IsHSTSPreloaded(host) {
		return true
	}
	now := h.clock()
	h.mu.Lock()
	defer h.mu.Unlock()
	first := true
	for d := host; d != ""; d = parentDomain(d) {
		if e, ok := h.dyn[d]; ok {
			if !e.Expires.After(now) {
				delete(h.dyn, d)
			} else if first || e.IncludeSubdomains {
				return true
			}
		}
		first = false
	}
	return false
}

// Upgrade returns the https (or wss) form of u if u is an http (ws) URL
// of a known HSTS host.
func (h *HSTS) Upgrade(u *url.URL) (*url.URL, bool) {
	if u == nil {
		return u, false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "ws":
	default:
		return u, false
	}
	if !h.ShouldUpgrade(u.Hostname()) {
		return u, false
	}
	return upgradeToSecure(u), true
}

// upgradeToSecure rewrites http→https and ws→wss; an explicit port 80
// becomes the default port, other ports are kept (RFC 6797 section 8.3).
func upgradeToSecure(u *url.URL) *url.URL {
	c := *u
	switch strings.ToLower(c.Scheme) {
	case "http":
		c.Scheme = "https"
	case "ws":
		c.Scheme = "wss"
	default:
		return &c
	}
	if c.Port() == "80" {
		c.Host = strings.TrimSuffix(c.Host, ":80")
	}
	return &c
}

// Entries returns the unexpired dynamic entries, sorted by host.
func (h *HSTS) Entries() []HSTSEntry {
	now := h.clock()
	h.mu.Lock()
	out := make([]HSTSEntry, 0, len(h.dyn))
	for _, e := range h.dyn {
		if e.Expires.After(now) {
			out = append(out, e)
		}
	}
	h.mu.Unlock()
	sort.Slice(out, func(a, b int) bool { return out[a].Host < out[b].Host })
	return out
}

// Import adds previously saved entries (e.g. from a profile) without
// calling OnChange. Expired, IP-address and malformed entries are
// dropped; expiry is capped at MaxHSTSAge from now.
func (h *HSTS) Import(entries []HSTSEntry) {
	now := h.clock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dyn == nil {
		h.dyn = map[string]HSTSEntry{}
	}
	for _, e := range entries {
		host := normalizeHSTSHost(e.Host)
		if host == "" || isIPHost(host) || len(host) > 253 || strings.ContainsAny(host, "/ \t\r\n:@") || !e.Expires.After(now) {
			continue
		}
		if e.Expires.After(now.Add(MaxHSTSAge)) {
			e.Expires = now.Add(MaxHSTSAge)
		}
		e.Host = host
		h.dyn[host] = e
	}
	h.enforceLimitLocked(now)
}

// Delete removes the dynamic entry for host (preloaded hosts stay).
func (h *HSTS) Delete(host string) {
	host = normalizeHSTSHost(host)
	h.mu.Lock()
	_, had := h.dyn[host]
	delete(h.dyn, host)
	h.mu.Unlock()
	if had && h.OnChange != nil {
		h.OnChange()
	}
}

// Clear removes all dynamic entries.
func (h *HSTS) Clear() {
	h.mu.Lock()
	had := len(h.dyn) > 0
	h.dyn = nil
	h.mu.Unlock()
	if had && h.OnChange != nil {
		h.OnChange()
	}
}
