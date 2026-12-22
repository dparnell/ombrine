package profile

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// History limits.
const (
	MaxHistoryVisits = 100000
	maxHistoryURL    = 8 << 10
	maxHistoryTitle  = 1 << 10
	maxJournalLine   = 64 << 10
)

// Visit is one history entry.
type Visit struct {
	URL   string    `json:"url"`
	Title string    `json:"title"`
	Time  time.Time `json:"time"`
}

// History is the browsing history: an in-memory list of visits backed by
// an append-only JSON-lines journal (in memory only for private
// profiles). The journal is compacted when it grows well beyond the live
// entries. Goroutine-safe.
type History struct {
	path string // "" in memory

	mu     sync.Mutex
	visits []Visit // oldest first
	f      *os.File
	lines  int // records in the journal
	closed bool
}

// journalRecord is one journal line: op "v" (visit), "t" (title of the
// latest visit of URL), "d" (delete URL), "c" (clear all).
type journalRecord struct {
	Op    string `json:"op"`
	URL   string `json:"u,omitempty"`
	Title string `json:"t,omitempty"`
	Time  int64  `json:"ts,omitempty"` // Unix milliseconds
}

func openHistory(path string) (*History, error) {
	h := &History{path: path}
	if err := h.load(); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *History) load() error {
	f, err := os.OpenFile(h.path, os.O_RDWR|os.O_CREATE, filePerm)
	if err != nil {
		return err
	}
	r := bufio.NewReaderSize(f, 64<<10)
	lastNL := true
	for {
		line, err := readLine(r, maxJournalLine)
		if len(line) > 0 {
			lastNL = line[len(line)-1] == '\n'
			h.apply(bytes.TrimSpace(line))
			h.lines++
		}
		if err != nil {
			break
		}
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return err
	}
	h.f = f
	if !lastNL {
		// A crash cut the last record short: terminate it so the next
		// append starts on a fresh line.
		f.Write([]byte{'\n'})
	}
	if h.lines > 2*len(h.visits)+1000 {
		h.compactLocked()
	}
	return nil
}

// readLine returns the next line (with its '\n'); overlong lines are
// skipped entirely.
func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) <= limit {
			buf = append(buf, chunk...)
		} else {
			buf = buf[:0:0]
			limit = -1 // discard the rest of this line
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if limit < 0 {
			// Skipped overlong line: report whether it was terminated.
			if len(chunk) > 0 && chunk[len(chunk)-1] == '\n' {
				return []byte{'\n'}, err
			}
			return []byte{'x'}, err
		}
		return buf, err
	}
}

// apply replays one journal record; malformed records are ignored.
func (h *History) apply(line []byte) {
	if len(line) == 0 {
		return
	}
	var rec journalRecord
	if json.Unmarshal(line, &rec) != nil {
		return
	}
	switch rec.Op {
	case "v":
		if rec.URL == "" || len(rec.URL) > maxHistoryURL {
			return
		}
		h.addLocked(Visit{URL: rec.URL, Title: truncTitle(rec.Title), Time: time.UnixMilli(rec.Time)})
	case "t":
		h.setTitleLocked(rec.URL, truncTitle(rec.Title))
	case "d":
		h.deleteLocked(rec.URL)
	case "c":
		h.visits = nil
	}
}

func truncTitle(t string) string {
	if len(t) <= maxHistoryTitle {
		return t
	}
	t = t[:maxHistoryTitle]
	for len(t) > 0 && t[len(t)-1]&0xC0 == 0x80 { // don't split a UTF-8 sequence
		t = t[:len(t)-1]
	}
	if len(t) > 0 && t[len(t)-1] >= 0xC0 {
		t = t[:len(t)-1]
	}
	return t
}

func (h *History) addLocked(v Visit) {
	h.visits = append(h.visits, v)
	if len(h.visits) > MaxHistoryVisits {
		n := len(h.visits) - MaxHistoryVisits
		h.visits = append(h.visits[:0:0], h.visits[n:]...)
	}
}

func (h *History) setTitleLocked(url, title string) bool {
	for i := len(h.visits) - 1; i >= 0; i-- {
		if h.visits[i].URL == url {
			h.visits[i].Title = title
			return true
		}
	}
	return false
}

func (h *History) deleteLocked(url string) bool {
	out := h.visits[:0]
	for _, v := range h.visits {
		if v.URL != url {
			out = append(out, v)
		}
	}
	removed := len(out) != len(h.visits)
	clear(h.visits[len(out):])
	h.visits = out
	return removed
}

// appendLocked writes one record to the journal (no-op in memory).
func (h *History) appendLocked(rec journalRecord) {
	if h.f == nil || h.closed {
		return
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	if _, err := h.f.Write(append(b, '\n')); err == nil {
		h.lines++
	}
	if h.lines > 2*len(h.visits)+1000 {
		h.compactLocked()
	}
}

// compactLocked rewrites the journal with just the live visits.
func (h *History) compactLocked() {
	if h.f == nil || h.closed {
		return
	}
	var buf bytes.Buffer
	for _, v := range h.visits {
		b, _ := json.Marshal(journalRecord{Op: "v", URL: v.URL, Title: v.Title, Time: v.Time.UnixMilli()})
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := writeFileAtomic(h.path, buf.Bytes()); err != nil {
		return
	}
	f, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND, filePerm)
	if err != nil {
		return
	}
	h.f.Close()
	h.f = f
	h.lines = len(h.visits)
}

// Add records a visit. URLs longer than 8 KiB are not recorded; titles
// are truncated to 1 KiB. A zero t means now.
func (h *History) Add(url, title string, t time.Time) {
	if url == "" || len(url) > maxHistoryURL {
		return
	}
	if t.IsZero() {
		t = time.Now()
	}
	title = truncTitle(title)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addLocked(Visit{URL: url, Title: title, Time: t})
	h.appendLocked(journalRecord{Op: "v", URL: url, Title: title, Time: t.UnixMilli()})
}

// SetTitle sets the title of the most recent visit of url (titles usually
// arrive after the visit is recorded).
func (h *History) SetTitle(url, title string) {
	title = truncTitle(title)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.setTitleLocked(url, title) {
		h.appendLocked(journalRecord{Op: "t", URL: url, Title: title})
	}
}

// Recent returns up to n visits, newest first (n <= 0: all).
func (h *History) Recent(n int) []Visit {
	return h.Search("", n)
}

// Search returns up to n visits (newest first, n <= 0: all) whose URL or
// title contains q, case-insensitively. Each URL is listed once (its most
// recent visit).
func (h *History) Search(q string, n int) []Visit {
	q = strings.ToLower(q)
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := map[string]bool{}
	var out []Visit
	for i := len(h.visits) - 1; i >= 0 && (n <= 0 || len(out) < n); i-- {
		v := h.visits[i]
		if seen[v.URL] {
			continue
		}
		seen[v.URL] = true
		if q == "" || strings.Contains(strings.ToLower(v.URL), q) || strings.Contains(strings.ToLower(v.Title), q) {
			out = append(out, v)
		}
	}
	return out
}

// Visits returns all visits, oldest first.
func (h *History) Visits() []Visit {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Visit(nil), h.visits...)
}

// Len returns the number of visits.
func (h *History) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.visits)
}

// Delete removes every visit of url.
func (h *History) Delete(url string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.deleteLocked(url) {
		h.appendLocked(journalRecord{Op: "d", URL: url})
	}
}

// Clear removes all history (and rewrites the journal empty).
func (h *History) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.visits = nil
	h.compactLocked()
}

func (h *History) close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	if h.f != nil {
		err := h.f.Close()
		h.f = nil
		return err
	}
	return nil
}
