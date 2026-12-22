package regexp

type nodeKind uint8

const (
	nEmpty   nodeKind = iota
	nChar             // c
	nClass            // set (raw, closure applied at compile when ic), neg, strs (v-mode)
	nDot              // dotAll
	nSeq              // kids
	nAlt              // kids
	nGroup            // capturing group idx, kids[0]
	nLook             // behind, neg, kids[0]
	nRepeat           // min, max (-1 = inf), greedy, kids[0], capLo..capHi
	nAssert           // akind
	nBackref          // refs (group indices), name for named refs
)

type assertKind uint8

const (
	aBegin assertKind = iota
	aEnd
	aWordB
	aNotWordB
)

type node struct {
	kind   nodeKind
	c      rune
	ic     bool // ignoreCase in effect
	ml     bool // multiline in effect (aBegin/aEnd)
	dotAll bool
	set    charSet
	neg    bool
	strs   [][]rune
	kids   []*node
	idx    int
	behind bool
	min    int
	max    int
	greedy bool
	capLo  int
	capHi  int
	akind  assertKind
	refs   []int
	name   string
}

// minMaxLen computes the minimum and maximum (-1 = unbounded/unknown)
// number of code units a node can consume.
func (n *node) minLen() int {
	switch n.kind {
	case nChar:
		if n.c >= 0x10000 {
			return 2
		}
		return 1
	case nClass:
		if len(n.strs) > 0 {
			m := -1
			for _, s := range n.strs {
				l := 0
				for _, c := range s {
					if c >= 0x10000 {
						l += 2
					} else {
						l++
					}
				}
				if m < 0 || l < m {
					m = l
				}
			}
			if !n.set.isEmpty() && (m < 0 || m > 1) {
				m = 1
			}
			if m < 0 {
				m = 0
			}
			return m
		}
		return 1
	case nDot:
		return 1
	case nSeq:
		t := 0
		for _, k := range n.kids {
			t += k.minLen()
			if t > 1<<30 {
				return 1 << 30
			}
		}
		return t
	case nAlt:
		m := -1
		for _, k := range n.kids {
			l := k.minLen()
			if m < 0 || l < m {
				m = l
			}
		}
		if m < 0 {
			m = 0
		}
		return m
	case nGroup:
		return n.kids[0].minLen()
	case nRepeat:
		l := n.kids[0].minLen()
		if l == 0 || n.min == 0 {
			return 0
		}
		if int64(l)*int64(n.min) > 1<<30 {
			return 1 << 30
		}
		return l * n.min
	}
	return 0
}
