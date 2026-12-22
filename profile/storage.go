package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"time"
)

// MaxStorageBytes caps one origin's localStorage (keys + values, UTF-8
// bytes). webapi enforces the 5M UTF-16 code unit Web Storage quota
// itself; this is a backstop for the disk.
const MaxStorageBytes = 16 << 20

// ErrQuotaExceeded is returned by Storage.Set beyond MaxStorageBytes.
var ErrQuotaExceeded = errors.New("QuotaExceededError: localStorage quota exceeded")

// Storage is one origin's localStorage area. Its method set matches
// webapi.Storage. Keys keep insertion order (Key(i)). All methods are
// goroutine-safe; every page of the origin should share one Storage (see
// Profile.LocalStorage).
type Storage struct {
	origin string
	onSet  func(*Storage) // marks the area dirty (nil: in memory); set before sharing

	mu   sync.Mutex
	m    map[string]string
	keys []string
	size int
}

// LocalStorage returns the localStorage area of a serialized origin (as
// produced by netload.Origin, e.g. "https://example.com"). Opaque origins
// ("null", "") get nil: such documents must not have storage (convert to
// webapi.Storage only after the nil check, or the interface is non-nil).
func (p *Profile) LocalStorage(origin string) *Storage {
	if origin == "" || origin == "null" {
		return nil
	}
	return p.storage.get(origin)
}

// Origin returns the origin this area belongs to.
func (s *Storage) Origin() string { return s.origin }

func (s *Storage) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.keys)
}

func (s *Storage) Key(i int) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= len(s.keys) {
		return "", false
	}
	return s.keys[i], true
}

func (s *Storage) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[key]
	return v, ok
}

func (s *Storage) Set(key, value string) error {
	s.mu.Lock()
	old, had := s.m[key]
	if had && old == value {
		s.mu.Unlock()
		return nil
	}
	ns := s.size + len(key) + len(value)
	if had {
		ns -= len(key) + len(old)
	}
	if ns > MaxStorageBytes {
		s.mu.Unlock()
		return ErrQuotaExceeded
	}
	s.size = ns
	s.m[key] = value
	if !had {
		s.keys = append(s.keys, key)
	}
	s.mu.Unlock()
	s.changed()
	return nil
}

func (s *Storage) Remove(key string) {
	s.mu.Lock()
	v, ok := s.m[key]
	if ok {
		s.size -= len(key) + len(v)
		delete(s.m, key)
		for i, k := range s.keys {
			if k == key {
				s.keys = append(s.keys[:i], s.keys[i+1:]...)
				break
			}
		}
	}
	s.mu.Unlock()
	if ok {
		s.changed()
	}
}

func (s *Storage) Clear() {
	s.mu.Lock()
	had := len(s.keys) > 0
	s.m = map[string]string{}
	s.keys = nil
	s.size = 0
	s.mu.Unlock()
	if had {
		s.changed()
	}
}

func (s *Storage) changed() {
	if s.onSet != nil {
		s.onSet(s)
	}
}

// storedItem is one key/value pair on disk.
type storedItem struct {
	K string `json:"k"`
	V string `json:"v"`
}

type storageFile struct {
	Version int          `json:"version"`
	Origin  string       `json:"origin"`
	Items   []storedItem `json:"items"`
}

func (s *Storage) snapshot() storageFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := storageFile{Version: formatVersion, Origin: s.origin, Items: make([]storedItem, 0, len(s.keys))}
	for _, k := range s.keys {
		f.Items = append(f.Items, storedItem{k, s.m[k]})
	}
	return f
}

// storageSet holds the open localStorage areas of a profile and saves
// the dirty ones (debounced).
type storageSet struct {
	dir   string // "" in memory
	saver *saver

	mu    sync.Mutex
	areas map[string]*Storage
	dirty map[*Storage]bool
}

func newStorageSet(dir string, delay time.Duration) *storageSet {
	ss := &storageSet{dir: dir, areas: map[string]*Storage{}, dirty: map[*Storage]bool{}}
	if dir != "" {
		ss.saver = newSaver(delay, ss.save)
	}
	return ss
}

// storageFileName maps an origin to a file name (origins contain ':'
// and '/', and may be long).
func storageFileName(origin string) string {
	h := sha256.Sum256([]byte(origin))
	return hex.EncodeToString(h[:16]) + ".json"
}

func (ss *storageSet) get(origin string) *Storage {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if s := ss.areas[origin]; s != nil {
		return s
	}
	s := &Storage{origin: origin, m: map[string]string{}}
	if ss.dir != "" {
		ss.load(s)
		s.onSet = ss.markDirty
	}
	ss.areas[origin] = s
	return s
}

// load fills s from its file; corrupt or foreign files are ignored.
func (ss *storageSet) load(s *Storage) {
	b, err := readFileLimited(filepath.Join(ss.dir, storageFileName(s.origin)), 2*MaxStorageBytes+1<<20)
	if err != nil || b == nil {
		return
	}
	var f storageFile
	if json.Unmarshal(b, &f) != nil || f.Version != formatVersion || f.Origin != s.origin {
		return
	}
	for _, it := range f.Items {
		if _, dup := s.m[it.K]; dup || s.size+len(it.K)+len(it.V) > MaxStorageBytes {
			continue
		}
		s.m[it.K] = it.V
		s.keys = append(s.keys, it.K)
		s.size += len(it.K) + len(it.V)
	}
}

func (ss *storageSet) markDirty(s *Storage) {
	ss.mu.Lock()
	ss.dirty[s] = true
	ss.mu.Unlock()
	ss.saver.mark()
}

func (ss *storageSet) save() error {
	ss.mu.Lock()
	dirty := ss.dirty
	ss.dirty = map[*Storage]bool{}
	ss.mu.Unlock()
	var errs []error
	for s := range dirty {
		b, err := json.Marshal(s.snapshot())
		if err == nil {
			err = writeFileAtomic(filepath.Join(ss.dir, storageFileName(s.origin)), b)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (ss *storageSet) flush() error { return ss.saver.flush() }

// close flushes; later changes stay in memory only.
func (ss *storageSet) close() error { return ss.saver.close() }
