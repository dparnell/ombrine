package ot

import (
	"sort"
	"strconv"
	"strings"
)

// feature flags
const (
	fGlobal      = 1 << iota
	fManualZWJ   // lookups don't skip ZWJ automatically
	fManualZWNJ  // lookups don't skip ZWNJ in context
	fPerSyllable // matching restricted to the current syllable
	fHasFallback
	fRandom
	fManualJoiners = fManualZWJ | fManualZWNJ
)

type featureReq struct {
	tag     Tag
	value   int // default value (global features)
	max     int
	flags   int
	stage   [2]int
	seq     int
	byIndex int // >=0: required feature index (tag ignored)
}

type pauseFunc func(sc *shapeCtx)

type mapBuilder struct {
	feats  []featureReq
	stage  [2]int
	pauses [2][]stagePause
	seq    int
}

type stagePause struct {
	stage int
	fn    pauseFunc
}

func (m *mapBuilder) add(tag string, value int, flags int) {
	m.seq++
	m.feats = append(m.feats, featureReq{tag: MakeTag(tag), value: value, max: value, flags: flags, stage: m.stage, seq: m.seq, byIndex: -1})
}

func (m *mapBuilder) enable(tag string, flags int) { m.add(tag, 1, flags|fGlobal) }

func (m *mapBuilder) disable(tag string) { m.add(tag, 0, fGlobal) }

func (m *mapBuilder) addGSUBPause(fn pauseFunc) {
	m.pauses[0] = append(m.pauses[0], stagePause{m.stage[0], fn})
	m.stage[0]++
}

func (m *mapBuilder) addGPOSPause(fn pauseFunc) {
	m.pauses[1] = append(m.pauses[1], stagePause{m.stage[1], fn})
	m.stage[1]++
}

type stageLookup struct {
	index       int
	mask        uint32
	autoZWJ     bool
	autoZWNJ    bool
	perSyllable bool
	random      bool
}

type stage struct {
	lookups []stageLookup
	pause   pauseFunc // run after the stage's lookups
}

type featureMap struct {
	tag        Tag
	mask       uint32
	one        uint32 // mask for value 1
	shift      int
	stage      [2]int
	found      [2]bool
	hasFallbck bool
}

type planKey struct {
	script   Script
	lang     string
	rtl      bool
	features string
}

type plan struct {
	key         planKey
	shaper      *shaperDef
	stages      [2][]stage
	feats       []featureMap
	globalMask  uint32
	scriptTag   [2]Tag
	foundScript [2]bool
	langSys     [2]data

	hasGPOSMark bool
	hasGPOSKern bool
	kernOff     bool // kern disabled by the user (no legacy kerning either)
	applyGPOS   bool
	zeroMarks   int
	fallbackPos bool
	shaperData  any
}

func (p *plan) mask(tag string) uint32 {
	t := MakeTag(tag)
	for i := range p.feats {
		if p.feats[i].tag == t {
			return p.feats[i].mask
		}
	}
	return 0
}

func (p *plan) oneMask(tag string) uint32 {
	t := MakeTag(tag)
	for i := range p.feats {
		if p.feats[i].tag == t {
			return p.feats[i].one
		}
	}
	return 0
}

const globalBit = uint32(1) << 31

// FeatureSetting is a user feature setting.
type FeatureSetting struct {
	Tag   string
	Value int
}

func featuresKey(fs []FeatureSetting) string {
	if len(fs) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, f := range fs {
		sb.WriteString(f.Tag)
		sb.WriteByte('=')
		sb.WriteString(strconv.Itoa(f.Value))
		sb.WriteByte(',')
	}
	return sb.String()
}

// getPlan returns the cached plan for the parameters.
func (f *Font) getPlan(script Script, lang string, rtl bool, user []FeatureSetting) *plan {
	key := planKey{script, lang, rtl, featuresKey(user)}
	f.planMu.Lock()
	p := f.plans[key]
	f.planMu.Unlock()
	if p != nil && len(f.coords) == 0 {
		return p
	}
	p = f.buildPlan(key, script, lang, rtl, user)
	if len(f.coords) == 0 {
		f.planMu.Lock()
		if len(f.plans) > 256 {
			clear(f.plans)
		}
		f.plans[key] = p
		f.planMu.Unlock()
	}
	return p
}

func (f *Font) buildPlan(key planKey, script Script, lang string, rtl bool, user []FeatureSetting) *plan {
	p := &plan{key: key}
	stags := scriptTags(script)
	ltags := languageTags(lang)
	tabs := [2]*layoutTable{f.gsub, f.gpos}
	for i, lt := range tabs {
		if lt != nil {
			lt.init()
			p.langSys[i], p.scriptTag[i], p.foundScript[i] = lt.langSys(stags, ltags)
		}
	}
	p.shaper = selectShaper(script, p)
	m := &mapBuilder{}
	m.enable("rvrn", 0)
	m.addGSUBPause(nil)
	if rtl {
		m.enable("rtla", 0)
	} else {
		m.enable("ltra", 0)
		m.enable("ltrm", 0)
	}
	if p.shaper.collect != nil {
		p.shaper.collect(m, p)
	}
	for _, t := range []string{"abvm", "blwm", "ccmp", "locl", "mark", "mkmk"} {
		m.enable(t, 0)
	}
	m.enable("rlig", fHasFallback)
	for _, t := range []string{"calt", "clig", "curs", "dist", "kern", "liga", "rclt"} {
		m.enable(t, 0)
	}
	if p.shaper.override != nil {
		p.shaper.override(m, p)
	}
	for _, u := range user {
		if len(u.Tag) != 4 {
			continue
		}
		v := u.Value
		if v < 0 {
			v = 0
		}
		if v > 0xFF {
			v = 0xFF
		}
		m.add(u.Tag, v, fGlobal)
		if u.Tag == "kern" {
			p.kernOff = v == 0
		}
	}
	f.compile(p, m)
	p.zeroMarks = p.shaper.zeroMarks
	p.hasGPOSMark = p.mask("mark") != 0 && p.featFound("mark", 1)
	p.hasGPOSKern = p.featFound("kern", 1)
	p.applyGPOS = f.gpos != nil
	p.fallbackPos = p.shaper.fallbackPos && !p.hasGPOSMark
	if p.shaper.dataCreate != nil {
		p.shaperData = p.shaper.dataCreate(f, p)
	}
	return p
}

func (p *plan) featFound(tag string, table int) bool {
	t := MakeTag(tag)
	for i := range p.feats {
		if p.feats[i].tag == t {
			return p.feats[i].found[table]
		}
	}
	return false
}

func bitStorage(v int) int {
	n := 0
	for v > 0 {
		n++
		v >>= 1
	}
	return n
}

func (f *Font) compile(p *plan, m *mapBuilder) {
	feats := m.feats
	sort.SliceStable(feats, func(i, j int) bool { return feats[i].tag < feats[j].tag })
	// merge duplicates (later additions override global values)
	var merged []featureReq
	for _, fr := range feats {
		n := len(merged)
		if n > 0 && merged[n-1].tag == fr.tag {
			mj := &merged[n-1]
			if fr.flags&fGlobal != 0 {
				mj.flags |= fGlobal
				mj.max = fr.max
				mj.value = fr.value
			} else {
				mj.flags &^= fGlobal
				mj.max = max(mj.max, fr.max)
			}
			mj.flags |= fr.flags & (fHasFallback | fManualJoiners | fPerSyllable | fRandom)
			mj.stage[0] = min(mj.stage[0], fr.stage[0])
			mj.stage[1] = min(mj.stage[1], fr.stage[1])
			continue
		}
		merged = append(merged, fr)
	}
	p.globalMask = globalBit
	nextBit := 0
	type featLookups struct {
		fm    featureMap
		lks   [2][]int
		flags int
	}
	var fls []featLookups
	for _, fr := range merged {
		if fr.max == 0 {
			continue
		}
		var fl featLookups
		found := false
		for t, lt := range [2]*layoutTable{f.gsub, f.gpos} {
			if lt == nil || p.langSys[t] == nil {
				continue
			}
			lks, ok := lt.featureLookups(p.langSys[t], fr.tag, f.coords)
			if ok {
				fl.lks[t] = lks
				fl.fm.found[t] = true
				found = true
			}
		}
		if !found && fr.flags&fHasFallback == 0 {
			continue
		}
		bitsNeeded := 0
		if fr.flags&fGlobal != 0 && fr.max == 1 {
			bitsNeeded = 0
		} else {
			bitsNeeded = bitStorage(fr.max)
		}
		if nextBit+bitsNeeded > 31 {
			continue
		}
		fm := &fl.fm
		fm.tag = fr.tag
		fm.stage = fr.stage
		fm.hasFallbck = fr.flags&fHasFallback != 0
		if bitsNeeded == 0 {
			fm.mask = globalBit
			fm.shift = 31
		} else {
			fm.shift = nextBit
			fm.mask = ((1 << bitsNeeded) - 1) << nextBit
			nextBit += bitsNeeded
		}
		fm.one = (1 << fm.shift) & fm.mask
		if fr.flags&fGlobal != 0 {
			p.globalMask |= (uint32(fr.value) << fm.shift) & fm.mask
		}
		fl.flags = fr.flags
		fls = append(fls, fl)
	}
	for _, fl := range fls {
		p.feats = append(p.feats, fl.fm)
	}
	// required features (stage 0, global)
	for t, lt := range [2]*layoutTable{f.gsub, f.gpos} {
		if lt == nil || p.langSys[t] == nil {
			continue
		}
		nstages := m.stage[t] + 1
		stages := make([]stage, nstages)
		var all [][]stageLookup = make([][]stageLookup, nstages)
		if req := lt.requiredFeatureTag(p.langSys[t]); req != 0 {
			reqIdx := p.langSys[t].u16(2)
			ft := lt.featureTable(reqIdx, f.coords)
			n := ft.u16(2)
			for k := 0; k < n && k < maxLookups; k++ {
				all[0] = append(all[0], stageLookup{index: ft.u16(4 + 2*k), mask: globalBit, autoZWJ: true, autoZWNJ: true})
			}
		}
		for _, fl := range fls {
			st := fl.fm.stage[t]
			if st >= nstages {
				st = nstages - 1
			}
			for _, li := range fl.lks[t] {
				if li >= len(lt.lookups) {
					continue
				}
				all[st] = append(all[st], stageLookup{index: li, mask: fl.fm.mask,
					autoZWJ: fl.flags&fManualZWJ == 0, autoZWNJ: fl.flags&fManualZWNJ == 0,
					perSyllable: fl.flags&fPerSyllable != 0, random: fl.flags&fRandom != 0})
			}
		}
		for s := range all {
			ls := all[s]
			sort.SliceStable(ls, func(i, j int) bool { return ls[i].index < ls[j].index })
			var out []stageLookup
			for _, l := range ls {
				if n := len(out); n > 0 && out[n-1].index == l.index {
					out[n-1].mask |= l.mask
					out[n-1].autoZWJ = out[n-1].autoZWJ && l.autoZWJ
					out[n-1].autoZWNJ = out[n-1].autoZWNJ && l.autoZWNJ
					continue
				}
				out = append(out, l)
			}
			stages[s].lookups = out
		}
		for _, sp := range m.pauses[t] {
			if sp.stage < nstages {
				stages[sp.stage].pause = sp.fn
			}
		}
		p.stages[t] = stages
	}
	// tables without the script still need pauses (shaper callbacks)
	for t := range p.stages {
		if p.stages[t] == nil {
			nstages := m.stage[t] + 1
			stages := make([]stage, nstages)
			for _, sp := range m.pauses[t] {
				if sp.stage < nstages {
					stages[sp.stage].pause = sp.fn
				}
			}
			p.stages[t] = stages
		}
	}
}

// ---- script and language tags ----

var scriptTagMap = map[Script][]string{
	"Arab": {"arab"}, "Syrc": {"syrc"}, "Hebr": {"hebr"}, "Thai": {"thai"}, "Laoo": {"lao "},
	"Hang": {"hang"}, "Deva": {"dev2", "deva"}, "Beng": {"bng2", "beng"}, "Guru": {"gur2", "guru"},
	"Gujr": {"gjr2", "gujr"}, "Orya": {"ory2", "orya"}, "Taml": {"tml2", "taml"}, "Telu": {"tel2", "telu"},
	"Knda": {"knd2", "knda"}, "Mlym": {"mlm2", "mlym"}, "Mymr": {"mym2", "mymr"}, "Khmr": {"khmr"},
	"Sinh": {"sinh"}, "Latn": {"latn"}, "Cyrl": {"cyrl"}, "Grek": {"grek"}, "Hani": {"hani"},
	"Hira": {"kana"}, "Kana": {"kana"}, "Tibt": {"tibt"}, "Mong": {"mong"}, "Ethi": {"ethi"},
	"Geor": {"geor"}, "Armn": {"armn"}, "Thaa": {"thaa"}, "Nkoo": {"nko "}, "Copt": {"copt"},
	"Yiii": {"yi  "}, "Vaii": {"vai "}, "Bopo": {"bopo"}, "Brai": {"brai"}, "Cans": {"cans"},
	"Cher": {"cher"}, "Ogam": {"ogam"}, "Runr": {"runr"}, "Tfng": {"tfng"}, "Java": {"java"},
	"Bali": {"bali"}, "Sund": {"sund"}, "Tglg": {"tglg"}, "Mand": {"mand"}, "Adlm": {"adlm"},
}

func scriptTags(s Script) []Tag {
	var out []Tag
	if ts, ok := scriptTagMap[s]; ok {
		for _, t := range ts {
			out = append(out, MakeTag(t))
		}
		return out
	}
	if len(s) == 4 && s != ScriptCommon && s != ScriptInherited && s != ScriptUnknown {
		return []Tag{MakeTag(strings.ToLower(string(s)))}
	}
	return nil
}

var langTagMap = map[string]string{
	"en": "ENG", "ar": "ARA", "fa": "FAR", "ur": "URD", "hi": "HIN", "mr": "MAR", "ne": "NEP", "sa": "SAN",
	"bn": "BEN", "as": "ASM", "pa": "PAN", "gu": "GUJ", "or": "ORI", "ta": "TAM", "te": "TEL", "kn": "KAN",
	"ml": "MAL", "si": "SNH", "th": "THA", "lo": "LAO", "km": "KHM", "my": "BRM", "ko": "KOR", "ja": "JAN",
	"zh": "ZHS", "he": "IWR", "yi": "JII", "tr": "TRK", "az": "AZE", "ro": "ROM", "mo": "MOL", "sr": "SRB",
	"mk": "MKD", "bg": "BGR", "ru": "RUS", "uk": "UKR", "be": "BEL", "de": "DEU", "nl": "NLD", "pl": "PLK",
	"cs": "CSY", "sk": "SKY", "hu": "HUN", "fi": "FIN", "sv": "SVE", "no": "NOR", "nb": "NOR", "nn": "NYN",
	"da": "DAN", "is": "ISL", "fr": "FRA", "es": "ESP", "ca": "CAT", "pt": "PTG", "it": "ITA", "el": "ELL",
	"vi": "VIT", "ku": "KUR", "ps": "PAS", "sd": "SND", "ug": "UYG", "ky": "KIR", "kk": "KAZ", "tt": "TAT",
	"ba": "BSH", "cv": "CHU", "mn": "MNG", "bo": "TIB", "dz": "DZN", "am": "AMH", "ti": "TGY", "hy": "HYE",
	"ka": "KAT", "ga": "IRI", "cy": "WEL", "eu": "EUQ", "gl": "GAL", "lt": "LTH", "lv": "LVI", "et": "ETI",
	"sl": "SLV", "hr": "HRV", "bs": "BOS", "sq": "SQI", "mt": "MTS", "ms": "MLY", "id": "IND", "jv": "JAV",
	"sw": "SWK", "yo": "YBA", "ig": "IBO", "ha": "HAU", "syr": "SYR", "ks": "KSH", "kok": "KOK", "mai": "MTH",
}

func languageTags(lang string) []Tag {
	if lang == "" {
		return nil
	}
	l := strings.ToLower(lang)
	if i := strings.IndexAny(l, "-_"); i >= 0 {
		rest := l[i+1:]
		l = l[:i]
		if l == "zh" {
			switch {
			case strings.Contains(rest, "hant"), strings.HasPrefix(rest, "tw"):
				return []Tag{MakeTag("ZHT"), MakeTag("ZHH")}
			case strings.HasPrefix(rest, "hk"), strings.HasPrefix(rest, "mo"):
				return []Tag{MakeTag("ZHH"), MakeTag("ZHT")}
			}
		}
	}
	if t, ok := langTagMap[l]; ok {
		return []Tag{MakeTag(t)}
	}
	if len(l) == 3 {
		return []Tag{MakeTag(strings.ToUpper(l))}
	}
	return nil
}
