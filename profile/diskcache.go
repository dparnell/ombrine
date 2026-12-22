package profile

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"browser/netload"
)

const (
	diskCacheMagic   = "BGCACHE1"
	maxDiskMetaBytes = 1 << 20
	// maxDiskEntryFraction: one entry may use at most 1/8 of the budget.
	maxDiskEntryFraction = 8
)

// DiskCache is an on-disk HTTP cache store (netload.CacheStore) with a
// size budget and LRU eviction. Each entry is one file named by the
// SHA-256 of its key (partition + URL), holding a JSON metadata block
// (key, partition, URL, status, headers, times, Vary values, body length
// and CRC32) followed by the body. Entries are written atomically and
// verified on read; corrupt or truncated files are dropped. The LRU order
// survives restarts through file modification times. Freshness and
// storability (Cache-Control, no-store, Vary) are decided by
// netload.Cache before anything reaches the store.
type DiskCache struct {
	dir      string
	maxBytes int64

	mu     sync.Mutex
	index  map[string]*diskEntry // key -> entry
	lru    *list.List            // front = most recently used
	size   int64
	closed bool
}

type diskEntry struct {
	key  string
	url  string
	file string
	size int64
	elem *list.Element
}

type diskMeta struct {
	Key          string            `json:"key"`
	Partition    string            `json:"partition"`
	URL          string            `json:"url"`
	Status       int               `json:"status"`
	Header       http.Header       `json:"header"`
	RequestTime  time.Time         `json:"reqTime"`
	ResponseTime time.Time         `json:"respTime"`
	Vary         map[string]string `json:"vary,omitempty"`
	BodyLen      int64             `json:"bodyLen"`
	BodyCRC      uint32            `json:"bodyCRC"`
}

var _ netload.CacheStore = (*DiskCache)(nil)

// OpenDiskCache opens (creating) a cache directory with a byte budget,
// indexing the entries already there.
func OpenDiskCache(dir string, maxBytes int64) (*DiskCache, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultCacheBytes
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	c := &DiskCache{dir: dir, maxBytes: maxBytes, index: map[string]*diskEntry{}, lru: list.New()}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type found struct {
		e     *diskEntry
		mtime time.Time
	}
	var all []found
	for _, de := range des {
		name := de.Name()
		path := filepath.Join(dir, name)
		if strings.HasPrefix(name, ".") && strings.Contains(name, ".tmp-") {
			os.Remove(path) // left over from a crash mid-write
			continue
		}
		if len(name) != 64 || !de.Type().IsRegular() {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		m, ok := readDiskMeta(path, info.Size())
		if !ok || diskFileName(m.Key) != name {
			os.Remove(path)
			continue
		}
		all = append(all, found{&diskEntry{key: m.Key, url: m.URL, file: name, size: info.Size()}, info.ModTime()})
	}
	// Oldest first, so PushFront leaves the newest at the front.
	sortFound := func(a, b found) int { return a.mtime.Compare(b.mtime) }
	slices.SortFunc(all, sortFound)
	for _, f := range all {
		f.e.elem = c.lru.PushFront(f.e)
		c.index[f.e.key] = f.e
		c.size += f.e.size
	}
	c.mu.Lock()
	c.evictLocked()
	c.mu.Unlock()
	return c, nil
}

func diskFileName(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// readDiskMeta reads and validates an entry's header against the file
// size (without reading the body).
func readDiskMeta(path string, fileSize int64) (*diskMeta, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	m, _, ok := parseDiskHeader(f, fileSize)
	return m, ok
}

func parseDiskHeader(r io.Reader, fileSize int64) (*diskMeta, int64, bool) {
	var hdr [len(diskCacheMagic) + 4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || string(hdr[:len(diskCacheMagic)]) != diskCacheMagic {
		return nil, 0, false
	}
	mlen := int64(binary.LittleEndian.Uint32(hdr[len(diskCacheMagic):]))
	if mlen <= 0 || mlen > maxDiskMetaBytes || int64(len(hdr))+mlen > fileSize {
		return nil, 0, false
	}
	mb := make([]byte, mlen)
	if _, err := io.ReadFull(r, mb); err != nil {
		return nil, 0, false
	}
	var m diskMeta
	if json.Unmarshal(mb, &m) != nil || m.Key == "" || m.BodyLen < 0 {
		return nil, 0, false
	}
	off := int64(len(hdr)) + mlen
	if off+m.BodyLen != fileSize {
		return nil, 0, false // truncated or padded
	}
	return &m, off, true
}

// Load returns the entry for key, verifying it on disk.
func (c *DiskCache) Load(key string) (*netload.CachedResponse, bool) {
	c.mu.Lock()
	e := c.index[key]
	if e == nil || c.closed {
		c.mu.Unlock()
		return nil, false
	}
	c.lru.MoveToFront(e.elem)
	path := filepath.Join(c.dir, e.file)
	c.mu.Unlock()

	r, ok := readDiskEntry(path, key)
	if !ok {
		c.mu.Lock()
		if cur := c.index[key]; cur == e {
			c.removeLocked(e)
		}
		c.mu.Unlock()
		return nil, false
	}
	now := time.Now()
	os.Chtimes(path, now, now) // LRU position across restarts (best effort)
	return r, true
}

func readDiskEntry(path, key string) (*netload.CachedResponse, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false
	}
	m, _, ok := parseDiskHeader(f, info.Size())
	if !ok || m.Key != key {
		return nil, false
	}
	body := make([]byte, m.BodyLen)
	if _, err := io.ReadFull(f, body); err != nil || crc32.ChecksumIEEE(body) != m.BodyCRC {
		return nil, false
	}
	return &netload.CachedResponse{Key: m.Key, Partition: m.Partition, URL: m.URL, Status: m.Status,
		Header: m.Header, Body: body, RequestTime: m.RequestTime, ResponseTime: m.ResponseTime, Vary: m.Vary}, true
}

// Save stores r (replacing any entry with the same key). Entries larger
// than 1/8 of the budget are not stored.
func (c *DiskCache) Save(r *netload.CachedResponse) {
	if r == nil || r.Key == "" {
		return
	}
	m := diskMeta{Key: r.Key, Partition: r.Partition, URL: r.URL, Status: r.Status, Header: r.Header,
		RequestTime: r.RequestTime, ResponseTime: r.ResponseTime, Vary: r.Vary,
		BodyLen: int64(len(r.Body)), BodyCRC: crc32.ChecksumIEEE(r.Body)}
	mb, err := json.Marshal(m)
	if err != nil || len(mb) > maxDiskMetaBytes {
		return
	}
	total := int64(len(diskCacheMagic)+4+len(mb)) + int64(len(r.Body))
	name := diskFileName(r.Key)
	if total > c.maxBytes/maxDiskEntryFraction {
		c.Delete(r.Key)
		return
	}
	var buf bytes.Buffer
	buf.Grow(int(total))
	buf.WriteString(diskCacheMagic)
	var l [4]byte
	binary.LittleEndian.PutUint32(l[:], uint32(len(mb)))
	buf.Write(l[:])
	buf.Write(mb)
	buf.Write(r.Body)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if err := writeFileAtomic(filepath.Join(c.dir, name), buf.Bytes()); err != nil {
		return
	}
	if old := c.index[r.Key]; old != nil {
		c.lru.Remove(old.elem)
		delete(c.index, r.Key)
		c.size -= old.size
	}
	e := &diskEntry{key: r.Key, url: r.URL, file: name, size: total}
	e.elem = c.lru.PushFront(e)
	c.index[r.Key] = e
	c.size += total
	c.evictLocked()
}

func (c *DiskCache) evictLocked() {
	for c.size > c.maxBytes && c.lru.Len() > 0 {
		c.removeLocked(c.lru.Back().Value.(*diskEntry))
	}
}

func (c *DiskCache) removeLocked(e *diskEntry) {
	c.lru.Remove(e.elem)
	delete(c.index, e.key)
	c.size -= e.size
	os.Remove(filepath.Join(c.dir, e.file))
}

// Delete removes the entry for key.
func (c *DiskCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.index[key]; e != nil && !c.closed {
		c.removeLocked(e)
	}
}

// DeleteURL removes the entries for url in every partition.
func (c *DiskCache) DeleteURL(url string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for _, e := range c.index {
		if e.url == url {
			c.removeLocked(e)
		}
	}
}

// Clear removes every entry.
func (c *DiskCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for _, e := range c.index {
		c.removeLocked(e)
	}
}

// Len returns the number of entries; Size their total bytes on disk.
func (c *DiskCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.index)
}

// Size returns the bytes used by entry files.
func (c *DiskCache) Size() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.size
}

func (c *DiskCache) close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}
