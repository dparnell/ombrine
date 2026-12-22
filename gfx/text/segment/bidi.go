package segment

// Unicode Bidirectional Algorithm (UAX #9, Unicode 15.1): paragraph level
// detection (P2/P3), explicit embeddings, overrides and isolates (X1–X10),
// weak types (W1–W7), bracket pairs (N0), neutrals (N1–N2), implicit levels
// (I1–I2) and trailing whitespace reset (L1, applied at paragraph end).

type bidiClass uint8

const (
	bcL bidiClass = iota
	bcR
	bcAL
	bcEN
	bcES
	bcET
	bcAN
	bcCS
	bcNSM
	bcBN
	bcB
	bcS
	bcWS
	bcON
	bcLRE
	bcLRO
	bcRLE
	bcRLO
	bcPDF
	bcLRI
	bcRLI
	bcFSI
	bcPDI
)

const maxBidiDepth = 125

// Direction is a paragraph base direction.
type Direction int

const (
	LTR  Direction = iota
	RTL            // right-to-left base direction
	Auto           // detect from the first strong character (rules P2/P3), defaulting to LTR
)

// BidiRun is a maximal run of text at one embedding level, in logical order.
// Odd levels are right-to-left.
type BidiRun struct {
	Start, End int // byte offsets
	Level      uint8
}

// BidiParagraph runs the bidi algorithm over s and returns the level runs in
// logical order, plus the base level of the (first) paragraph. Paragraph
// separators (class B) split s into paragraphs that are resolved
// independently (each with its own level when base is Auto). Characters
// removed by rule X9 take the level of the preceding character. Rule L1 is
// applied as if each paragraph were a single line.
func BidiParagraph(s string, base Direction) (runs []BidiRun, baseLevel uint8) {
	if s == "" {
		if base == RTL {
			return nil, 1
		}
		return nil, 0
	}
	rs, offs := decode(s)
	levels, paraLevels := bidiLevels(rs, base)
	if len(paraLevels) > 0 {
		baseLevel = paraLevels[0]
	}
	start := 0
	for i := 1; i <= len(rs); i++ {
		if i == len(rs) || levels[i] != levels[start] {
			runs = append(runs, BidiRun{Start: offs[start], End: offs[i], Level: levels[start]})
			start = i
		}
	}
	return runs, baseLevel
}

// BidiLevels returns the resolved embedding level of every rune of s (in
// rune order, X9-removed characters filled from their neighbour) and the
// base level of the first paragraph.
func BidiLevels(s string, base Direction) (levels []uint8, baseLevel uint8) {
	rs, _ := decode(s)
	lv, paras := bidiLevels(rs, base)
	if len(paras) > 0 {
		baseLevel = paras[0]
	} else if base == RTL {
		baseLevel = 1
	}
	return lv, baseLevel
}

// ReorderRuns implements rule L2 for a single line: it returns the indices of
// runs in visual (left-to-right) order.
func ReorderRuns(runs []BidiRun) []int {
	idx := make([]int, len(runs))
	if len(runs) == 0 {
		return idx
	}
	lv := make([]uint8, len(runs))
	var hi, loOdd uint8 = 0, 255
	for i, r := range runs {
		idx[i] = i
		lv[i] = r.Level
		if r.Level > hi {
			hi = r.Level
		}
		if r.Level&1 == 1 && r.Level < loOdd {
			loOdd = r.Level
		}
	}
	if loOdd == 255 {
		return idx
	}
	for level := hi; level >= loOdd && level > 0; level-- {
		for i := 0; i < len(idx); {
			if lv[i] < level {
				i++
				continue
			}
			j := i
			for j < len(idx) && lv[j] >= level {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				idx[a], idx[b] = idx[b], idx[a]
				lv[a], lv[b] = lv[b], lv[a]
			}
			i = j
		}
	}
	return idx
}

// bidiLevels resolves levels for all runes; removed characters are filled.
func bidiLevels(rs []rune, base Direction) ([]uint8, []uint8) {
	levels := make([]uint8, len(rs))
	var paras []uint8
	start := 0
	for i := 0; i <= len(rs); i++ {
		if i == len(rs) || bidiProp(rs[i]) == bcB {
			end := i
			if i < len(rs) {
				end = i + 1 // the separator belongs to the paragraph
			}
			if end > start {
				p := newBidiPara(rs[start:end], base)
				p.resolve()
				p.fillRemoved()
				copy(levels[start:end], p.levels)
				paras = append(paras, p.paraLevel)
			}
			start = end
		}
	}
	return levels, paras
}

type bidiPara struct {
	rs        []rune
	orig      []bidiClass // original classes
	types     []bidiClass // working classes
	levels    []uint8
	removed   []bool
	matchPDI  []int // for isolate initiators: index of matching PDI or -1
	matchInit []int // for PDIs: index of matching initiator or -1
	paraLevel uint8
	embed     []uint8 // explicit embedding levels (after X1–X8)
}

func newBidiPara(rs []rune, base Direction) *bidiPara {
	n := len(rs)
	p := &bidiPara{
		rs:        rs,
		orig:      make([]bidiClass, n),
		types:     make([]bidiClass, n),
		levels:    make([]uint8, n),
		removed:   make([]bool, n),
		matchPDI:  make([]int, n),
		matchInit: make([]int, n),
	}
	for i, r := range rs {
		c := bidiProp(r)
		p.orig[i] = c
		p.types[i] = c
		p.matchPDI[i] = -1
		p.matchInit[i] = -1
	}
	// BD9: matching PDIs.
	var stack []int
	for i, c := range p.orig {
		switch c {
		case bcLRI, bcRLI, bcFSI:
			stack = append(stack, i)
		case bcPDI:
			if len(stack) > 0 {
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				p.matchPDI[j] = i
				p.matchInit[i] = j
			}
		case bcB:
			stack = stack[:0]
		}
	}
	switch base {
	case LTR:
		p.paraLevel = 0
	case RTL:
		p.paraLevel = 1
	default:
		if p.firstStrong(0, n) == bcL || p.firstStrong(0, n) == bcON {
			p.paraLevel = 0
		} else {
			p.paraLevel = 1
		}
	}
	return p
}

// firstStrong implements P2 over [from, to): returns bcL, bcR (also for AL)
// or bcON when there is no strong character.
func (p *bidiPara) firstStrong(from, to int) bidiClass {
	for i := from; i < to; i++ {
		switch p.orig[i] {
		case bcL:
			return bcL
		case bcR, bcAL:
			return bcR
		case bcLRI, bcRLI, bcFSI:
			if m := p.matchPDI[i]; m >= 0 {
				i = m
			} else {
				return bcON
			}
		case bcB:
			return bcON
		}
	}
	return bcON
}

type stackEntry struct {
	level    uint8
	override bidiClass // bcON = neutral
	isolate  bool
}

func (p *bidiPara) resolve() {
	n := len(p.rs)
	// X1–X8
	stack := make([]stackEntry, 0, maxBidiDepth+2)
	stack = append(stack, stackEntry{level: p.paraLevel, override: bcON})
	overflowIsolate, overflowEmbed, validIsolate := 0, 0, 0
	for i := 0; i < n; i++ {
		top := stack[len(stack)-1]
		c := p.orig[i]
		switch c {
		case bcRLE, bcLRE, bcRLO, bcLRO:
			p.levels[i] = top.level
			p.removed[i] = true
			var nl uint8
			if c == bcRLE || c == bcRLO {
				nl = (top.level + 1) | 1
			} else {
				nl = (top.level + 2) &^ 1
			}
			if nl <= maxBidiDepth && overflowIsolate == 0 && overflowEmbed == 0 {
				ov := bcON
				if c == bcRLO {
					ov = bcR
				} else if c == bcLRO {
					ov = bcL
				}
				stack = append(stack, stackEntry{level: nl, override: ov})
			} else if overflowIsolate == 0 {
				overflowEmbed++
			}
		case bcRLI, bcLRI, bcFSI:
			p.levels[i] = top.level
			if top.override != bcON {
				p.types[i] = top.override
			}
			rtl := c == bcRLI
			if c == bcFSI {
				end := n
				if m := p.matchPDI[i]; m >= 0 {
					end = m
				}
				rtl = p.firstStrong(i+1, end) == bcR
			}
			var nl uint8
			if rtl {
				nl = (top.level + 1) | 1
			} else {
				nl = (top.level + 2) &^ 1
			}
			if nl <= maxBidiDepth && overflowIsolate == 0 && overflowEmbed == 0 {
				validIsolate++
				stack = append(stack, stackEntry{level: nl, override: bcON, isolate: true})
			} else {
				overflowIsolate++
			}
		case bcPDI:
			if overflowIsolate > 0 {
				overflowIsolate--
			} else if validIsolate > 0 {
				overflowEmbed = 0
				for len(stack) > 1 && !stack[len(stack)-1].isolate {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 1 {
					stack = stack[:len(stack)-1]
				}
				validIsolate--
			}
			top = stack[len(stack)-1]
			p.levels[i] = top.level
			if top.override != bcON {
				p.types[i] = top.override
			}
		case bcPDF:
			p.levels[i] = top.level
			p.removed[i] = true
			if overflowIsolate > 0 {
			} else if overflowEmbed > 0 {
				overflowEmbed--
			} else if !top.isolate && len(stack) >= 2 {
				stack = stack[:len(stack)-1]
			}
		case bcB:
			p.levels[i] = p.paraLevel
		case bcBN:
			p.levels[i] = top.level
			p.removed[i] = true
		default:
			p.levels[i] = top.level
			if top.override != bcON {
				p.types[i] = top.override
			}
		}
	}

	// X10: isolating run sequences. Sequence boundaries (sos/eos) use the
	// explicit embedding levels, so snapshot them before I1/I2 run.
	p.embed = append([]uint8(nil), p.levels...)
	for _, seq := range p.runSequences() {
		p.resolveSequence(seq)
	}

	// L1 (with the paragraph as a single line).
	trailing := true
	for i := n - 1; i >= 0; i-- {
		switch p.orig[i] {
		case bcS, bcB:
			p.levels[i] = p.paraLevel
			trailing = true
		case bcWS, bcFSI, bcLRI, bcRLI, bcPDI:
			if trailing {
				p.levels[i] = p.paraLevel
			}
		case bcBN, bcLRE, bcRLE, bcLRO, bcRLO, bcPDF:
			if trailing {
				p.levels[i] = p.paraLevel
			}
		default:
			trailing = false
		}
	}
}

// runSequences computes the isolating run sequences (BD13) as lists of
// indices of non-removed characters.
func (p *bidiPara) runSequences() [][]int {
	n := len(p.rs)
	// level runs
	var runs [][]int
	var cur []int
	var curLevel uint8
	for i := 0; i < n; i++ {
		if p.removed[i] {
			continue
		}
		if cur != nil && p.levels[i] != curLevel {
			runs = append(runs, cur)
			cur = nil
		}
		if cur == nil {
			curLevel = p.levels[i]
		}
		cur = append(cur, i)
	}
	if cur != nil {
		runs = append(runs, cur)
	}
	runOf := make(map[int]int, len(runs)) // first index of run -> run number
	for k, r := range runs {
		runOf[r[0]] = k
	}
	var seqs [][]int
	for _, r := range runs {
		first := r[0]
		if p.orig[first] == bcPDI && p.matchInit[first] >= 0 {
			continue // continuation of a sequence started earlier
		}
		seq := append([]int(nil), r...)
		for {
			last := seq[len(seq)-1]
			c := p.orig[last]
			if c != bcLRI && c != bcRLI && c != bcFSI {
				break
			}
			m := p.matchPDI[last]
			if m < 0 {
				break
			}
			k, ok := runOf[m]
			if !ok {
				break
			}
			seq = append(seq, runs[k]...)
		}
		seqs = append(seqs, seq)
	}
	return seqs
}

func dirOf(level uint8) bidiClass {
	if level&1 == 1 {
		return bcR
	}
	return bcL
}

func (p *bidiPara) resolveSequence(seq []int) {
	n := len(p.rs)
	level := p.embed[seq[0]]
	// sos
	prevLevel := p.paraLevel
	for i := seq[0] - 1; i >= 0; i-- {
		if !p.removed[i] {
			prevLevel = p.embed[i]
			break
		}
	}
	sos := dirOf(max(level, prevLevel))
	last := seq[len(seq)-1]
	nextLevel := p.paraLevel
	if c := p.orig[last]; !((c == bcLRI || c == bcRLI || c == bcFSI) && true) {
		for i := last + 1; i < n; i++ {
			if !p.removed[i] {
				nextLevel = p.embed[i]
				break
			}
		}
	}
	eos := dirOf(max(level, nextLevel))

	t := make([]bidiClass, len(seq))
	for k, i := range seq {
		t[k] = p.types[i]
	}
	// W1
	for k := range t {
		if t[k] == bcNSM {
			if k == 0 {
				t[k] = sos
			} else if pt := t[k-1]; pt == bcLRI || pt == bcRLI || pt == bcFSI || pt == bcPDI {
				t[k] = bcON
			} else {
				t[k] = pt
			}
		}
	}
	// W2, W3
	lastStrong := sos
	for k := range t {
		switch t[k] {
		case bcL, bcR:
			lastStrong = t[k]
		case bcAL:
			lastStrong = bcAL
			t[k] = bcR
		case bcEN:
			if lastStrong == bcAL {
				t[k] = bcAN
			}
		}
	}
	// W4
	for k := 1; k+1 < len(t); k++ {
		switch t[k] {
		case bcES:
			if t[k-1] == bcEN && t[k+1] == bcEN {
				t[k] = bcEN
			}
		case bcCS:
			if t[k-1] == bcEN && t[k+1] == bcEN {
				t[k] = bcEN
			} else if t[k-1] == bcAN && t[k+1] == bcAN {
				t[k] = bcAN
			}
		}
	}
	// W5
	for k := 0; k < len(t); k++ {
		if t[k] != bcET {
			continue
		}
		j := k
		for j < len(t) && t[j] == bcET {
			j++
		}
		if (k > 0 && t[k-1] == bcEN) || (j < len(t) && t[j] == bcEN) {
			for m := k; m < j; m++ {
				t[m] = bcEN
			}
		}
		k = j - 1
	}
	// W6
	for k := range t {
		switch t[k] {
		case bcES, bcET, bcCS:
			t[k] = bcON
		}
	}
	// W7
	lastStrong = sos
	for k := range t {
		switch t[k] {
		case bcL, bcR:
			lastStrong = t[k]
		case bcEN:
			if lastStrong == bcL {
				t[k] = bcL
			}
		}
	}

	e := dirOf(level)
	p.resolveBrackets(seq, t, sos, e)

	// N1, N2
	isNI := func(c bidiClass) bool {
		switch c {
		case bcB, bcS, bcWS, bcON, bcLRI, bcRLI, bcFSI, bcPDI:
			return true
		}
		return false
	}
	strongDir := func(c bidiClass) bidiClass {
		if c == bcEN || c == bcAN {
			return bcR
		}
		return c
	}
	for k := 0; k < len(t); k++ {
		if !isNI(t[k]) {
			continue
		}
		j := k
		for j < len(t) && isNI(t[j]) {
			j++
		}
		before := sos
		if k > 0 {
			before = strongDir(t[k-1])
		}
		after := eos
		if j < len(t) {
			after = strongDir(t[j])
		}
		d := e
		if before == after {
			d = before
		}
		for m := k; m < j; m++ {
			t[m] = d
		}
		k = j - 1
	}

	// I1, I2
	for k, i := range seq {
		lv := p.levels[i]
		if lv&1 == 0 {
			switch t[k] {
			case bcR:
				lv++
			case bcAN, bcEN:
				lv += 2
			}
		} else {
			switch t[k] {
			case bcL, bcEN, bcAN:
				lv++
			}
		}
		p.levels[i] = lv
		p.types[i] = t[k]
	}
}

// resolveBrackets applies rule N0 to the sequence.
func (p *bidiPara) resolveBrackets(seq []int, t []bidiClass, sos, e bidiClass) {
	type pair struct{ open, close int }
	type opener struct {
		pos  int
		want rune
	}
	var stack []opener
	var pairs []pair
	canon := func(r rune) rune {
		switch r {
		case 0x2329:
			return 0x3008
		case 0x232A:
			return 0x3009
		}
		return r
	}
outer:
	for k, i := range seq {
		if t[k] != bcON {
			continue
		}
		pr, open, ok := bracketOf(p.rs[i])
		if !ok {
			continue
		}
		if open {
			if len(stack) >= 63 {
				break outer
			}
			stack = append(stack, opener{k, canon(pr)})
			continue
		}
		r := canon(p.rs[i])
		for j := len(stack) - 1; j >= 0; j-- {
			if stack[j].want == r {
				pairs = append(pairs, pair{stack[j].pos, k})
				stack = stack[:j]
				break
			}
		}
	}
	if len(pairs) == 0 {
		return
	}
	// sort by opening position (insertion sort; pairs are few and nearly sorted)
	for a := 1; a < len(pairs); a++ {
		for b := a; b > 0 && pairs[b].open < pairs[b-1].open; b-- {
			pairs[b], pairs[b-1] = pairs[b-1], pairs[b]
		}
	}
	strong := func(c bidiClass) bidiClass {
		switch c {
		case bcL:
			return bcL
		case bcR, bcEN, bcAN, bcAL:
			return bcR
		}
		return bcON
	}
	for _, pr := range pairs {
		foundE, foundO := false, false
		for k := pr.open + 1; k < pr.close; k++ {
			s := strong(t[k])
			if s == e {
				foundE = true
				break
			}
			if s != bcON {
				foundO = true
			}
		}
		var d bidiClass
		switch {
		case foundE:
			d = e
		case foundO:
			prev := sos
			for k := pr.open - 1; k >= 0; k-- {
				if s := strong(t[k]); s != bcON {
					prev = s
					break
				}
			}
			if prev != e {
				d = prev
			} else {
				d = e
			}
		default:
			continue
		}
		t[pr.open], t[pr.close] = d, d
		for _, k := range [2]int{pr.open, pr.close} {
			for m := k + 1; m < len(t) && p.orig[seq[m]] == bcNSM; m++ {
				t[m] = d
			}
		}
	}
}

// fillRemoved gives X9-removed characters the level of the preceding
// character (or the following one at paragraph start).
func (p *bidiPara) fillRemoved() {
	n := len(p.rs)
	last := -1
	for i := 0; i < n; i++ {
		if p.removed[i] {
			if last >= 0 {
				p.levels[i] = p.levels[last]
			}
			continue
		}
		if last < 0 {
			for j := 0; j < i; j++ {
				p.levels[j] = p.levels[i]
			}
		}
		last = i
	}
	if last < 0 {
		for i := range p.levels {
			p.levels[i] = p.paraLevel
		}
	}
}
