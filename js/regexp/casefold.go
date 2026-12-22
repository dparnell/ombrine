package regexp

import (
	"sort"
	"sync"
	"unicode"
)

// Case-insensitive matching follows the spec's Canonicalize(rer, ch):
//   - unicode modes (u or v): simple case folding (CaseFolding.txt C+S);
//   - otherwise: toUppercase, unless that yields more than one code unit or
//     maps a non-ASCII character to ASCII.
//
// We precompute equivalence classes ("orbits") of characters that share a
// canonical value so that character sets can be closed under case
// equivalence at compile time.

// multiUpper lists BMP characters whose full (SpecialCasing) uppercase
// mapping has more than one code point; Canonicalize leaves them alone in
// non-unicode mode even when a simple uppercase mapping exists.
var multiUpper = charSet{
	{0x00DF, 0x00DF}, {0x0149, 0x0149}, {0x01F0, 0x01F0}, {0x0390, 0x0390},
	{0x03B0, 0x03B0}, {0x0587, 0x0587}, {0x1E96, 0x1E9A}, {0x1F50, 0x1F50},
	{0x1F52, 0x1F52}, {0x1F54, 0x1F54}, {0x1F56, 0x1F56}, {0x1F80, 0x1FAF},
	{0x1FB2, 0x1FB4}, {0x1FB6, 0x1FB7}, {0x1FBC, 0x1FBC}, {0x1FC2, 0x1FC4},
	{0x1FC6, 0x1FC7}, {0x1FCC, 0x1FCC}, {0x1FD2, 0x1FD3}, {0x1FD6, 0x1FD7},
	{0x1FE2, 0x1FE4}, {0x1FE6, 0x1FE7}, {0x1FF2, 0x1FF4}, {0x1FF6, 0x1FF7},
	{0x1FFC, 0x1FFC}, {0xFB00, 0xFB06}, {0xFB13, 0xFB17},
}

func computeCanonLegacy(c rune) rune {
	if c < 128 {
		if c >= 'a' && c <= 'z' {
			return c - 32
		}
		return c
	}
	if c >= 0x10000 || (c >= 0xD800 && c <= 0xDFFF) {
		return c
	}
	if multiUpper.has(c) {
		return c
	}
	u := unicode.ToUpper(c)
	if u < 128 || u > 0xFFFF {
		return c
	}
	return u
}

// scf returns the simple case folding of c.
func scf(c rune) rune {
	switch {
	case c == 0x130 || c == 0x131:
		return c
	case c == 0x1FD3:
		return 0x390
	case c == 0x1FE3:
		return 0x3B0
	case c == 0xFB05:
		return 0xFB06
	case (c >= 0x13A0 && c <= 0x13F5) || (c >= 0x13F8 && c <= 0x13FD) || (c >= 0xAB70 && c <= 0xABBF):
		// Cherokee folds to uppercase.
		return unicode.ToUpper(c)
	}
	if unicode.SimpleFold(c) == c {
		return c
	}
	return unicode.ToLower(unicode.ToUpper(c))
}

type foldTables struct {
	canon   map[rune]rune   // non-identity canonical values
	classes map[rune][]rune // canonical value -> all members (len >= 2)
	keys    []rune          // sorted canonical values of classes
}

var (
	legacyOnce, unicodeOnce sync.Once
	legacyFold, unicodeFold *foldTables
	legacyCanonBMP          []uint16
)

func buildLegacy() {
	t := &foldTables{canon: map[rune]rune{}, classes: map[rune][]rune{}}
	legacyCanonBMP = make([]uint16, 0x10000)
	for c := rune(0); c < 0x10000; c++ {
		k := computeCanonLegacy(c)
		legacyCanonBMP[c] = uint16(k)
		if k != c {
			t.canon[c] = k
		}
	}
	for c, k := range t.canon {
		if _, ok := t.classes[k]; !ok {
			t.classes[k] = []rune{k}
		}
		t.classes[k] = append(t.classes[k], c)
	}
	t.finish()
	legacyFold = t
}

func buildUnicode() {
	t := &foldTables{canon: map[rune]rune{}, classes: map[rune][]rune{}}
	seen := map[rune]bool{}
	// All case-sensitive characters lie below U+20000.
	for c := rune(0); c < 0x20000; c++ {
		if seen[c] {
			continue
		}
		f := unicode.SimpleFold(c)
		if f == c {
			continue
		}
		orbit := []rune{c}
		seen[c] = true
		for ; f != c; f = unicode.SimpleFold(f) {
			orbit = append(orbit, f)
			seen[f] = true
		}
		k := scf(c)
		for _, m := range orbit {
			if scf(m) != k {
				// Inconsistent derivation; fall back to the smallest member.
				k = orbit[0]
				for _, x := range orbit {
					if x < k {
						k = x
					}
				}
				break
			}
		}
		for _, m := range orbit {
			if m != k {
				t.canon[m] = k
			}
		}
		t.classes[k] = orbit
	}
	t.finish()
	unicodeFold = t
}

func (t *foldTables) finish() {
	for k, members := range t.classes {
		t.keys = append(t.keys, k)
		// sort members
		for i := 1; i < len(members); i++ {
			for j := i; j > 0 && members[j] < members[j-1]; j-- {
				members[j], members[j-1] = members[j-1], members[j]
			}
		}
	}
	for i := 1; i < len(t.keys); i++ {
		for j := i; j > 0 && t.keys[j] < t.keys[j-1]; j-- {
			t.keys[j], t.keys[j-1] = t.keys[j-1], t.keys[j]
		}
	}
}

func getFold(unicodeMode bool) *foldTables {
	if unicodeMode {
		unicodeOnce.Do(buildUnicode)
		return unicodeFold
	}
	legacyOnce.Do(buildLegacy)
	return legacyFold
}

// canonicalize implements Canonicalize(rer, ch) for ignoreCase matching.
func canonicalize(c rune, unicodeMode bool) rune {
	if unicodeMode {
		if c < 128 {
			if c >= 'A' && c <= 'Z' {
				return c + 32
			}
			return c
		}
		t := getFold(true)
		if k, ok := t.canon[c]; ok {
			return k
		}
		return c
	}
	if c < 128 {
		if c >= 'a' && c <= 'z' {
			return c - 32
		}
		return c
	}
	if c > 0xFFFF {
		return c
	}
	getFold(false)
	return rune(legacyCanonBMP[c])
}

// caseClosure returns the set of all characters whose canonical value is
// the canonical value of some member of s.
func caseClosure(s charSet, unicodeMode bool) charSet {
	t := getFold(unicodeMode)
	size := 0
	for _, x := range s {
		size += int(x.hi-x.lo) + 1
		if size > 4096 {
			break
		}
	}
	var extra []rng
	if size <= 4096 {
		for _, x := range s {
			for c := x.lo; c <= x.hi; c++ {
				k := c
				if v, ok := t.canon[c]; ok {
					k = v
				}
				if members, ok := t.classes[k]; ok {
					for _, m := range members {
						if m != c {
							extra = append(extra, rng{m, m})
						}
					}
				}
			}
		}
	} else {
		for _, k := range t.keys {
			members := t.classes[k]
			hit := false
			for _, m := range members {
				if s.has(m) {
					hit = true
					break
				}
			}
			if hit {
				for _, m := range members {
					extra = append(extra, rng{m, m})
				}
			}
		}
	}
	if len(extra) == 0 {
		return s
	}
	return union(s, normalize(extra))
}

// caseVariants returns all characters equivalent to c (including c).
func caseVariants(c rune, unicodeMode bool) []rune {
	t := getFold(unicodeMode)
	k := canonicalize(c, unicodeMode)
	if members, ok := t.classes[k]; ok {
		return members
	}
	return []rune{c}
}

type foldPair struct{ c, k rune }

// unicodeFoldPairs lists (c, scf(c)) for all c with scf(c) != c, sorted.
var unicodeFoldPairs = sync.OnceValue(func() []foldPair {
	t := getFold(true)
	out := make([]foldPair, 0, len(t.canon))
	for c, k := range t.canon {
		out = append(out, foldPair{c, k})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].c < out[j].c })
	return out
})

// simpleFoldSet implements MaybeSimpleCaseFolding for v-mode: maps every
// member to its canonical (scf) value.
func simpleFoldSet(s charSet) charSet {
	pairs := unicodeFoldPairs()
	var remove, add []rng
	i := 0
	for _, x := range s {
		for i < len(pairs) && pairs[i].c < x.lo {
			i++
		}
		for j := i; j < len(pairs) && pairs[j].c <= x.hi; j++ {
			remove = append(remove, rng{pairs[j].c, pairs[j].c})
			add = append(add, rng{pairs[j].k, pairs[j].k})
		}
	}
	if len(remove) == 0 {
		return s
	}
	return union(subtract(s, normalize(remove)), normalize(add))
}

// foldedUniverse is AllCharacters for v-mode with ignoreCase: code points
// whose simple case folding is themselves.
var foldedUniverse = sync.OnceValue(func() charSet {
	var nonCanon []rng
	for _, p := range unicodeFoldPairs() {
		nonCanon = append(nonCanon, rng{p.c, p.c})
	}
	return complement(normalize(nonCanon), maxCodePoint)
})
