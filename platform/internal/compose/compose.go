// Package compose implements X11 Compose-file parsing and the Compose /
// dead-key sequence state machine shared by the X11 and Wayland backends.
//
// The file format is the one of libX11 and libxkbcommon:
//
//	<Multi_key> <a> <e> : "æ" ae   # comment
//	include "%L"
//
// Parsing is bounded in input size, include depth, number of sequences
// and sequence length; malformed lines are skipped. Nothing in a Compose
// file can make the parser panic or run unboundedly.
package compose

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"browser/platform/internal/keysym"
	"browser/platform/internal/ptypes"
)

// Limits.
const (
	MaxFileBytes    = 4 << 20
	MaxIncludeDepth = 4
	MaxSequences    = 200000
	MaxSequenceLen  = 16
	maxNodes        = 1 << 20
	maxResultBytes  = 256
	maxTotalBytes   = 16 << 20 // all files read through includes
	maxLineBytes    = 4096
)

// SystemDir is the X11 locale directory (%S).
var SystemDir = "/usr/share/X11/locale"

type node struct {
	leaf   bool
	text   string
	ks     uint32 // result keysym (0 if none)
	parent int32
	nkids  int32
}

// Table is a parsed set of compose sequences (a trie). A nil *Table never
// composes.
type Table struct {
	nodes []node // nodes[0] is the root
	kids  map[uint64]int32
	nseq  int
}

// Len returns the number of sequences in the table.
func (t *Table) Len() int {
	if t == nil {
		return 0
	}
	return t.nseq
}

// Options configures Load and include resolution.
type Options struct {
	Locale   string                            // e.g. "en_US.UTF-8"; "" = from LC_ALL/LC_CTYPE/LANG
	Home     string                            // "" = $HOME
	ReadFile func(path string) ([]byte, error) // nil = os.ReadFile with size cap
}

func newTable() *Table {
	return &Table{nodes: []node{{parent: -1}}, kids: map[uint64]int32{}}
}

func key(parent int32, ks uint32) uint64 { return uint64(uint32(parent))<<32 | uint64(norm(ks)) }

// norm maps Unicode keysyms (0x01000000|U) to the legacy keysym for the
// same character, so that <U20AC> in a Compose file matches EuroSign.
func norm(ks uint32) uint32 {
	if ks >= 0x01000100 && ks <= 0x0110ffff {
		if k := keysym.FromRune(rune(ks - 0x01000000)); k != 0 {
			return k
		}
	}
	return ks
}

func (t *Table) child(n int32, ks uint32) int32 {
	if c, ok := t.kids[key(n, ks)]; ok {
		return c
	}
	return -1
}

// add inserts a sequence. Semantics follow xkbcommon: an identical
// sequence is overridden; a new sequence extending an existing leaf turns
// that leaf into a prefix (the longer one wins); a new sequence that is a
// strict prefix of existing ones is ignored.
func (t *Table) add(seq []uint32, text string, ks uint32) {
	if len(seq) == 0 || len(seq) > MaxSequenceLen {
		return
	}
	n := int32(0)
	for i, s := range seq {
		c := t.child(n, s)
		last := i == len(seq)-1
		if c < 0 {
			if len(t.nodes) >= maxNodes || t.nseq >= MaxSequences {
				return
			}
			c = int32(len(t.nodes))
			t.nodes = append(t.nodes, node{parent: n})
			t.kids[key(n, s)] = c
			t.nodes[n].nkids++
			if last {
				t.nseq++
			}
		} else if last {
			if t.nodes[c].nkids > 0 {
				return // strict prefix of a longer sequence: ignored
			}
		} else if t.nodes[c].leaf {
			// Existing shorter sequence becomes a prefix.
			t.nodes[c].leaf = false
			t.nodes[c].text = ""
			t.nodes[c].ks = 0
			t.nseq--
		}
		n = c
	}
	nd := &t.nodes[n]
	if !nd.leaf {
		nd.leaf = true
	}
	nd.text, nd.ks = text, ks
}

// Lookup returns the result of a complete sequence (for tests/debugging).
func (t *Table) Lookup(seq ...uint32) (string, bool) {
	if t == nil {
		return "", false
	}
	n := int32(0)
	for _, s := range seq {
		if n = t.child(n, s); n < 0 {
			return "", false
		}
	}
	if !t.nodes[n].leaf {
		return "", false
	}
	return t.nodes[n].text, true
}

// --- parsing ---

type parser struct {
	t       *Table
	opts    *Options
	locale  string
	home    string
	total   int
	visited map[string]int
}

// Parse parses one Compose file's contents. include directives are
// resolved through opts.ReadFile (bounded depth and size).
func Parse(src []byte, opts *Options) (*Table, error) {
	p := newParser(opts)
	if err := p.parse(src, 0); err != nil {
		return nil, err
	}
	return p.t, nil
}

func newParser(opts *Options) *parser {
	if opts == nil {
		opts = &Options{}
	}
	p := &parser{t: newTable(), opts: opts, visited: map[string]int{}}
	p.locale = opts.Locale
	if p.locale == "" {
		p.locale = envLocale()
	}
	p.home = opts.Home
	if p.home == "" {
		p.home = os.Getenv("HOME")
	}
	return p
}

var errTooLarge = errors.New("compose: file too large")

func (p *parser) parse(src []byte, depth int) error {
	if len(src) > MaxFileBytes {
		return errTooLarge
	}
	p.total += len(src)
	if p.total > maxTotalBytes {
		return errTooLarge
	}
	for len(src) > 0 {
		ln := src
		if i := bytes.IndexByte(src, '\n'); i >= 0 {
			ln, src = src[:i], src[i+1:]
		} else {
			src = nil
		}
		if len(ln) <= maxLineBytes {
			p.line(ln, depth)
		}
	}
	return nil
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' }

func skipSpace(b []byte, i int) int {
	for i < len(b) && isSpace(b[i]) {
		i++
	}
	return i
}

func (p *parser) line(b []byte, depth int) {
	i := skipSpace(b, 0)
	if i >= len(b) || b[i] == '#' {
		return
	}
	if bytes.HasPrefix(b[i:], []byte("include")) {
		j := skipSpace(b, i+7)
		if j < len(b) && b[j] == '"' {
			s, _, ok := parseString(b, j)
			if ok {
				p.include(s, depth)
			}
		}
		return
	}
	// LHS: [modifiers] <keysym>... ':'
	var seq []uint32
	for {
		i = skipSpace(b, i)
		if i >= len(b) {
			return
		}
		if b[i] == ':' {
			i++
			break
		}
		if b[i] == '<' {
			j := bytes.IndexByte(b[i+1:], '>')
			if j < 0 {
				return
			}
			name := string(b[i+1 : i+1+j])
			i += j + 2
			ks, ok := keysym.FromName(name)
			if !ok {
				return // unknown keysym: skip the line
			}
			if len(seq) >= MaxSequenceLen {
				return
			}
			seq = append(seq, ks)
			continue
		}
		// Modifier specification (ignored, like xkbcommon) or garbage.
		j := i
		for j < len(b) && !isSpace(b[j]) && b[j] != '<' && b[j] != ':' {
			j++
		}
		word := string(b[i:j])
		w := strings.TrimLeft(word, "!~")
		switch w {
		case "", "None", "Shift", "Ctrl", "Lock", "Caps", "Alt", "Meta", "Mod1", "Mod2", "Mod3", "Mod4", "Mod5":
		default:
			return
		}
		i = j
	}
	if len(seq) == 0 {
		return
	}
	// RHS: ["string"] [keysym]
	i = skipSpace(b, i)
	var text string
	var ks uint32
	have := false
	if i < len(b) && b[i] == '"' {
		s, n, ok := parseString(b, i)
		if !ok {
			return
		}
		text, i, have = s, n, true
	}
	i = skipSpace(b, i)
	if i < len(b) && b[i] != '#' {
		j := i
		for j < len(b) && !isSpace(b[j]) && b[j] != '#' {
			j++
		}
		if k, ok := keysym.FromName(string(b[i:j])); ok {
			ks, have = k, true
			if text == "" {
				if r := keysym.ToRune(k); r >= 0x20 {
					text = string(r)
				}
			}
		} else if !have {
			return
		}
	}
	if !have {
		return
	}
	p.t.add(seq, text, ks)
}

// parseString parses a double-quoted string starting at b[i]=='"' and
// returns the decoded (valid UTF-8) text and the index after the quote.
func parseString(b []byte, i int) (string, int, bool) {
	var out []byte
	i++
	for i < len(b) {
		c := b[i]
		switch {
		case c == '"':
			if len(out) > maxResultBytes {
				return "", 0, false
			}
			return strings.ToValidUTF8(string(out), "\uFFFD"), i + 1, true
		case c == '\\' && i+1 < len(b):
			i++
			c = b[i]
			switch {
			case c == 'n':
				out = append(out, '\n')
				i++
			case c == 'r':
				out = append(out, '\r')
				i++
			case c == 't':
				out = append(out, '\t')
				i++
			case c == 'x' || c == 'X':
				i++
				v, n := 0, 0
				for n < 2 && i < len(b) && isHexDigit(b[i]) {
					v = v*16 + hexVal(b[i])
					i++
					n++
				}
				if n == 0 {
					return "", 0, false
				}
				out = append(out, byte(v))
			case c >= '0' && c <= '7':
				v, n := 0, 0
				for n < 3 && i < len(b) && b[i] >= '0' && b[i] <= '7' {
					v = v*8 + int(b[i]-'0')
					i++
					n++
				}
				if v > 255 {
					return "", 0, false
				}
				out = append(out, byte(v))
			default:
				out = append(out, c)
				i++
			}
		default:
			out = append(out, c)
			i++
		}
		if len(out) > maxResultBytes {
			return "", 0, false
		}
	}
	return "", 0, false
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return int(c-'A') + 10
}

// expand resolves %L, %H, %S and %% in an include path.
func (p *parser) expand(s string) (string, bool) {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			sb.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			return "", false
		}
		i++
		switch s[i] {
		case '%':
			sb.WriteByte('%')
		case 'H':
			if p.home == "" {
				return "", false
			}
			sb.WriteString(p.home)
		case 'S':
			sb.WriteString(SystemDir)
		case 'L':
			f := localeComposeFile(p.locale, p.read)
			if f == "" {
				return "", false
			}
			sb.WriteString(f)
		default:
			return "", false
		}
		if sb.Len() > 4096 {
			return "", false
		}
	}
	return sb.String(), true
}

func (p *parser) include(s string, depth int) {
	if depth+1 > MaxIncludeDepth {
		return
	}
	path, ok := p.expand(s)
	if !ok || path == "" {
		return
	}
	if p.visited[path] > 0 {
		return // include loop
	}
	data, err := p.read(path)
	if err != nil {
		return
	}
	p.visited[path]++
	p.parse(data, depth+1)
	p.visited[path]--
}

func (p *parser) read(path string) ([]byte, error) {
	if p.opts.ReadFile != nil {
		b, err := p.opts.ReadFile(path)
		if err == nil && len(b) > MaxFileBytes {
			return nil, errTooLarge
		}
		return b, err
	}
	return readFileCapped(path, MaxFileBytes)
}

func readFileCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("compose: not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errTooLarge
	}
	return b, nil
}

func envLocale() string {
	for _, v := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return s
		}
	}
	return "C"
}

// localeComposeFile maps a locale name to its Compose file path via
// compose.dir (resolving locale.alias first). "" if not found.
func localeComposeFile(locale string, read func(string) ([]byte, error)) string {
	if locale == "" || len(locale) > 256 {
		return ""
	}
	names := []string{locale}
	if alias := lookupTable(SystemDir+"/locale.alias", locale, read, false); alias != "" {
		names = append(names, alias)
	}
	// Normalise utf8 spellings ("en_US.utf8" -> "en_US.UTF-8").
	if i := strings.IndexByte(locale, '.'); i >= 0 {
		cs := strings.ToLower(strings.ReplaceAll(locale[i+1:], "-", ""))
		if at := strings.IndexByte(cs, '@'); at >= 0 {
			cs = cs[:at]
		}
		if cs == "utf8" {
			names = append(names, locale[:i]+".UTF-8")
		}
	}
	for _, n := range names {
		if f := lookupTable(SystemDir+"/compose.dir", n, read, true); f != "" {
			if strings.HasPrefix(f, "/") {
				return f
			}
			return SystemDir + "/" + f
		}
	}
	return ""
}

// lookupTable searches a two-column file (compose.dir: "file: locale",
// locale.alias: "alias: locale"). For compose.dir the locale is the
// second column and the file the first; for locale.alias the alias is the
// first column and the result the second.
func lookupTable(path, name string, read func(string) ([]byte, error), composeDir bool) string {
	data, err := read(path)
	if err != nil || len(data) > MaxFileBytes {
		return ""
	}
	for _, ln := range strings.Split(string(data), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || ln[0] == '#' {
			continue
		}
		f := strings.Fields(ln)
		if len(f) < 2 {
			continue
		}
		a, b := strings.TrimSuffix(f[0], ":"), f[1]
		if composeDir {
			if b == name {
				return a
			}
		} else if a == name {
			return b
		}
	}
	return ""
}

// Load loads the user's compose table: $XCOMPOSEFILE, else ~/.XCompose,
// else the locale's system Compose file, falling back to en_US.UTF-8.
func Load(opts *Options) (*Table, error) {
	p := newParser(opts)
	var cands []string
	if f := os.Getenv("XCOMPOSEFILE"); f != "" && (opts == nil || opts.ReadFile == nil) {
		cands = append(cands, f)
	}
	if p.home != "" {
		cands = append(cands, p.home+"/.XCompose")
	}
	if f := localeComposeFile(p.locale, p.read); f != "" {
		cands = append(cands, f)
	}
	cands = append(cands, SystemDir+"/en_US.UTF-8/Compose")
	var lastErr error = errors.New("compose: no compose file found")
	for _, path := range cands {
		data, err := p.read(path)
		if err != nil {
			lastErr = err
			continue
		}
		p.visited[path]++
		if err := p.parse(data, 0); err != nil {
			return nil, err
		}
		return p.t, nil
	}
	return nil, lastErr
}

// --- state machine ---

// Status is the result of feeding a keysym to a State.
type Status int

const (
	Nothing   Status = iota // not part of a sequence
	Composing               // sequence in progress
	Composed                // sequence complete; Text has the result
	Cancelled               // sequence aborted by a non-matching key
)

// State tracks an in-progress compose sequence.
type State struct {
	t    *Table
	cur  int32
	text string
}

// NewState returns a compose state machine for t (t may be nil).
func NewState(t *Table) *State { return &State{t: t} }

// Composing reports whether a sequence is in progress.
func (s *State) Composing() bool { return s != nil && s.cur != 0 }

// Reset aborts any sequence in progress.
func (s *State) Reset() {
	if s != nil {
		s.cur = 0
	}
}

// Text returns the result of the last Composed status.
func (s *State) Text() string {
	if s == nil {
		return ""
	}
	return s.text
}

// Feed advances the state machine with a key press.
func (s *State) Feed(ks uint32) Status {
	if s == nil || s.t == nil || len(s.t.nodes) <= 1 || ks == 0 {
		return Nothing
	}
	if keysym.IsModifier(ks) {
		return Nothing
	}
	c := s.t.child(s.cur, ks)
	if c < 0 {
		if s.cur != 0 {
			s.cur = 0
			return Cancelled
		}
		return Nothing
	}
	n := &s.t.nodes[c]
	if n.leaf {
		s.cur = 0
		s.text = n.text
		return Composed
	}
	s.cur = c
	return Composing
}

// KeyDown computes the DOM key value and the inserted text for a key press
// of keysym ks with modifiers mods, running the compose state machine (s
// may be nil for no compose).
func (s *State) KeyDown(ks uint32, mods ptypes.Mods) (key, text string) {
	key, printable := keysym.Key(ks)
	if ks == 0 {
		key = "Unidentified"
	}
	shortcut := mods&(ptypes.ModCtrl|ptypes.ModAlt|ptypes.ModMeta) != 0
	plain := func() (string, string) {
		if printable && !shortcut {
			return key, key
		}
		return key, ""
	}
	if keysym.IsModifier(ks) {
		return key, ""
	}
	if shortcut && !s.Composing() {
		return key, ""
	}
	switch s.Feed(ks) {
	case Composing:
		switch {
		case keysym.IsDead(ks):
			return "Dead", ""
		case ks == keysym.MultiKey:
			return "Compose", ""
		}
		return key, ""
	case Composed:
		t := s.Text()
		if utf8.RuneCountInString(t) == 1 {
			if r, _ := utf8.DecodeRuneInString(t); r >= 0x20 && r != 0x7f {
				return t, t
			}
		}
		return key, t
	case Cancelled:
		return key, ""
	}
	return plain()
}
