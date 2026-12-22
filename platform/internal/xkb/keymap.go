// Package xkb is a minimal, defensive parser and evaluator for XKB text
// keymaps (XKB_KEYMAP_FORMAT_TEXT_V1), the format Wayland compositors send
// with wl_keyboard.keymap (xkbcommon's xkb_keymap_get_as_string or the
// output of `xkbcomp -xkb`).
//
// It understands keycodes and aliases, key types (with virtual modifiers
// resolved through the modifier map and compat interpretations), symbols
// with several groups and levels, the modifier map and per-key repeat. It
// does not run XKB actions: the compositor tracks modifier and group state
// and sends it with wl_keyboard.modifiers; KeySym maps (keycode, mods,
// group) to a keysym.
//
// Hostile input never panics or hangs: the source size, nesting, key,
// group, level, type and modifier counts are all bounded, and the lexer
// streams tokens.
package xkb

import (
	"errors"
	"sort"
	"strings"

	"browser/platform/internal/keysym"
	"browser/platform/internal/ptypes"
)

// Real modifier bits.
const (
	modShift   = 1 << 0
	modLock    = 1 << 1
	modControl = 1 << 2
	modMod1    = 1 << 3
	modMod2    = 1 << 4
	modMod4    = 1 << 6
	modMod5    = 1 << 7
)

type entry struct {
	mask     uint32
	level    int
	preserve uint32
}

type keyType struct {
	name    string
	mask    uint32
	entries []entry
}

// level returns the shift level for the effective modifiers and the mask
// of modifiers consumed by the type.
func (t *keyType) level(eff uint32) (int, uint32) {
	m := eff & t.mask
	for _, e := range t.entries {
		if m == e.mask {
			return e.level, t.mask &^ e.preserve
		}
	}
	return 0, t.mask
}

type group struct {
	typ  *keyType
	syms []uint32
}

type key struct {
	groups []group
	repeat bool
}

// Keymap is a parsed keymap. It is immutable and safe for concurrent use.
type Keymap struct {
	keys    map[uint32]*key
	codes   []uint32 // sorted keycodes
	vmods   []string
	vmodMap []uint32 // resolved mask per virtual modifier (own bit if unmapped)
	vmodSet []bool   // mapped to real modifiers
}

// Parse parses an XKB text keymap.
func Parse(src []byte) (*Keymap, error) {
	if len(src) > MaxKeymapBytes {
		return nil, errTooLarge
	}
	b := newBuilder()
	p := &parser{lx: newLexer(string(src)), b: b}
	if err := p.parseBlock(0, false); err != nil {
		return nil, err
	}
	return b.finish()
}

// builtinTypes are the standard xkeyboard-config types, used when a
// keymap references (or the default heuristics pick) a type it does not
// define.
const builtinTypes = `
type "ONE_LEVEL" { modifiers= none; map[None]= Level1; };
type "TWO_LEVEL" { modifiers= Shift; map[Shift]= Level2; };
type "ALPHABETIC" { modifiers= Shift+Lock; map[Shift]= Level2; map[Lock]= Level2; };
type "KEYPAD" { modifiers= Shift+NumLock; map[None]= Level1; map[Shift]= Level2;
	map[NumLock]= Level2; map[Shift+NumLock]= Level1; };
type "FOUR_LEVEL" { modifiers= Shift+LevelThree; map[None]= Level1; map[Shift]= Level2;
	map[LevelThree]= Level3; map[Shift+LevelThree]= Level4; };
type "FOUR_LEVEL_ALPHABETIC" { modifiers= Shift+Lock+LevelThree; map[None]= Level1;
	map[Shift]= Level2; map[Lock]= Level2; map[LevelThree]= Level3;
	map[Shift+LevelThree]= Level4; map[Lock+LevelThree]= Level4;
	map[Shift+Lock+LevelThree]= Level3; };
type "FOUR_LEVEL_SEMIALPHABETIC" { modifiers= Shift+Lock+LevelThree; map[None]= Level1;
	map[Shift]= Level2; map[Lock]= Level2; map[LevelThree]= Level3;
	map[Shift+LevelThree]= Level4; map[Lock+LevelThree]= Level3;
	preserve[Lock+LevelThree]= Lock; map[Shift+Lock+LevelThree]= Level4;
	preserve[Shift+Lock+LevelThree]= Lock; };
type "FOUR_LEVEL_KEYPAD" { modifiers= Shift+NumLock+LevelThree; map[None]= Level1;
	map[Shift]= Level2; map[NumLock]= Level2; map[LevelThree]= Level3;
	map[Shift+LevelThree]= Level4; map[NumLock+LevelThree]= Level4;
	map[Shift+NumLock+LevelThree]= Level3; };
};`

// defaultVmodSyms derives virtual modifier mappings from keysyms on keys
// in the modifier map when the compat section does not provide them.
var defaultVmodSyms = map[uint32][]string{
	keysym.NumLock:        {"NumLock"},
	keysym.AltL:           {"Alt"},
	keysym.AltR:           {"Alt"},
	keysym.MetaL:          {"Meta"},
	keysym.MetaR:          {"Meta"},
	keysym.SuperL:         {"Super"},
	keysym.SuperR:         {"Super"},
	keysym.HyperL:         {"Hyper"},
	keysym.HyperR:         {"Hyper"},
	keysym.ISOLevel3Shift: {"LevelThree"},
	keysym.ISOLevel5Shift: {"LevelFive"},
	keysym.ModeSwitch:     {"AltGr", "ModeSwitch"},
	keysym.ScrollLock:     {"ScrollLock"},
}

func (b *builder) finish() (*Keymap, error) {
	// Built-in types need NumLock and LevelThree to exist (appended after
	// the declared virtual modifiers, so wire indices are unaffected).
	b.declareVmod("NumLock")
	b.declareVmod("LevelThree")
	bp := &parser{lx: newLexer("xkb_types {" + builtinTypes), b: b, builtin: true}
	if err := bp.parseBlock(0, false); err != nil {
		return nil, errors.New("xkb: internal error in built-in types: " + err.Error())
	}

	// Resolve key names to keycodes.
	resolve := func(name string) (uint32, bool) {
		for i := 0; i < 4; i++ {
			if kc, ok := b.keycodes[name]; ok {
				return kc, true
			}
			a, ok := b.aliases[name]
			if !ok {
				return 0, false
			}
			name = a
		}
		return 0, false
	}
	type resolvedKey struct {
		raw    *rawKey
		modmap uint8
	}
	rkeys := map[uint32]*resolvedKey{}
	for _, name := range b.keyOrder {
		kc, ok := resolve(name)
		if !ok {
			continue
		}
		rkeys[kc] = &resolvedKey{raw: b.keys[name]}
	}
	if len(rkeys) == 0 {
		return nil, errNoKeys
	}
	codes := make([]uint32, 0, len(rkeys))
	for kc := range rkeys {
		codes = append(codes, kc)
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i] < codes[j] })

	for name, m := range b.modmap {
		if kc, ok := resolve(name); ok {
			if rk := rkeys[kc]; rk != nil {
				rk.modmap |= m
			}
		}
	}
	if len(b.modmapSym) > 0 {
		// A keysym in modifier_map names the lowest keycode bearing it.
		symKey := map[uint32]uint32{}
		for i := len(codes) - 1; i >= 0; i-- {
			for _, g := range rkeys[codes[i]].raw.groups {
				for _, s := range g.syms {
					symKey[s] = codes[i]
				}
			}
		}
		for _, ms := range b.modmapSym {
			if kc, ok := symKey[ms.sym]; ok {
				rkeys[kc].modmap |= ms.mods
			}
		}
	}

	// Virtual modifier mapping: explicit values, compat interpretations,
	// per-key virtualMods, then keysym defaults for still-unmapped ones.
	nv := len(b.vmods)
	vreal := make([]uint8, nv)
	for i, m := range b.vmodExpl {
		if i < nv {
			vreal[i] |= m
		}
	}
	// Index interpretations by keysym; wildcard ("Any") ones are few in
	// real keymaps and capped here so the matching below stays linear.
	bySym := map[uint32][]int{}
	var anyInterps []int
	for i := range b.interps {
		if b.interps[i].any {
			if len(anyInterps) < maxAnyInterps {
				anyInterps = append(anyInterps, i)
			}
		} else {
			bySym[b.interps[i].sym] = append(bySym[b.interps[i].sym], i)
		}
	}
	matches := func(in *interp, level int, modmap uint8) bool {
		if in.level1 && level > 0 {
			return false
		}
		want := in.mods.real
		if in.mods.all {
			want = 0xff
		}
		switch in.pred {
		case predAnyOf:
			return modmap&want != 0
		case predNoneOf:
			return modmap&want == 0
		case predAllOf:
			return modmap&want == want
		case predExactly:
			return modmap == want
		}
		return true // AnyOfOrNone
	}
	matchInterpSlow := func(sym uint32, level int, modmap uint8) *interp {
		for _, i := range bySym[sym] {
			if matches(&b.interps[i], level, modmap) {
				return &b.interps[i]
			}
		}
		for _, i := range anyInterps {
			if matches(&b.interps[i], level, modmap) {
				return &b.interps[i]
			}
		}
		return nil
	}
	// Memoized per (keysym, modmap, level>0): keeps hostile keymaps with
	// many same-keysym interpretations linear.
	memo := map[uint64]*interp{}
	matchInterp := func(sym uint32, level int, modmap uint8) *interp {
		mk := uint64(sym)<<9 | uint64(modmap)<<1
		if level > 0 {
			mk |= 1
		}
		if in, ok := memo[mk]; ok {
			return in
		}
		in := matchInterpSlow(sym, level, modmap)
		memo[mk] = in
		return in
	}
	for _, kc := range codes {
		rk := rkeys[kc]
		if rk.modmap == 0 {
			continue
		}
		for i := 0; i < nv; i++ {
			if rk.raw.vmods.vm&(1<<i) != 0 {
				vreal[i] |= rk.modmap
			}
		}
		if len(b.interps) == 0 {
			continue
		}
		for _, g := range rk.raw.groups {
			for lv, s := range g.syms {
				if s == 0 {
					continue
				}
				if in := matchInterp(s, lv, rk.modmap); in != nil && in.vmod >= 0 && in.vmod < nv {
					vreal[in.vmod] |= rk.modmap
				}
			}
		}
	}
	for _, kc := range codes {
		rk := rkeys[kc]
		if rk.modmap == 0 {
			continue
		}
		for _, g := range rk.raw.groups {
			for _, s := range g.syms {
				for _, name := range defaultVmodSyms[s] {
					if i, ok := b.vmodIdx[strings.ToLower(name)]; ok && vreal[i] == 0 {
						vreal[i] = rk.modmap
					}
				}
			}
		}
	}
	km := &Keymap{keys: map[uint32]*key{}, codes: codes, vmods: b.vmods,
		vmodMap: make([]uint32, nv), vmodSet: make([]bool, nv)}
	for i := 0; i < nv; i++ {
		// Shift, Lock and Control are never virtual modifier targets in
		// practice, but allow them (xkbcommon does).
		if vreal[i] != 0 {
			km.vmodMap[i] = uint32(vreal[i])
			km.vmodSet[i] = true
		} else {
			km.vmodMap[i] = 1 << (8 + i)
		}
	}
	resolveMods := func(ms modset) uint32 {
		m := uint32(ms.real)
		vm := ms.vm
		if ms.all {
			m = 0xff
			vm = 1<<nv - 1
		}
		for i := 0; i < nv; i++ {
			if vm&(1<<i) != 0 {
				m |= km.vmodMap[i]
			}
		}
		return m
	}

	// Resolve types.
	types := map[string]*keyType{}
	convert := func(name string, rt *rawType) *keyType {
		t := &keyType{name: name, mask: resolveMods(rt.mods)}
		for _, e := range rt.entries {
			mask := resolveMods(e.mods) & t.mask
			// xkbcommon: an entry whose modifiers are all unbound
			// virtual modifiers is inactive.
			if mask == 0 && !e.mods.empty() && e.mods.real == 0 && !e.mods.all {
				allUnbound := true
				for i := 0; i < nv; i++ {
					if e.mods.vm&(1<<i) != 0 && km.vmodSet[i] {
						allUnbound = false
					}
				}
				if allUnbound {
					continue
				}
			}
			t.entries = append(t.entries, entry{mask: mask, level: e.level,
				preserve: resolveMods(e.preserve) & t.mask})
		}
		return t
	}
	lookupType := func(name string) *keyType {
		if t, ok := types[name]; ok {
			return t
		}
		var t *keyType
		if rt, ok := b.types[name]; ok {
			t = convert(name, rt)
		} else if rt, ok := b.builtin[name]; ok {
			t = convert(name, rt)
		} else {
			return nil
		}
		types[name] = t
		return t
	}

	for _, kc := range codes {
		rk := rkeys[kc].raw
		n := 0
		for i := maxGroups - 1; i >= 0; i-- {
			if rk.groups[i].set {
				n = i + 1
				break
			}
		}
		k := &key{groups: make([]group, n)}
		for gi := 0; gi < n; gi++ {
			rg := rk.groups[gi]
			syms := rg.syms
			name := rg.typ
			if name == "" {
				name = rk.defaultType
			}
			var t *keyType
			if name != "" {
				t = lookupType(name)
			}
			if t == nil {
				t = lookupType(defaultTypeName(syms))
			}
			if t == nil {
				t = &keyType{name: "ONE_LEVEL"}
			}
			k.groups[gi] = group{typ: t, syms: syms}
		}
		switch {
		case rk.repeat < 0:
			k.repeat = false
		case rk.repeat > 0:
			k.repeat = true
		default:
			k.repeat = true
			if n > 0 && len(k.groups[0].syms) > 0 && keysym.IsModifier(k.groups[0].syms[0]) {
				k.repeat = false
			}
		}
		km.keys[kc] = k
	}
	return km, nil
}

// defaultTypeName implements the xkbcomp/xkbcommon automatic type choice.
func defaultTypeName(syms []uint32) string {
	n := len(syms)
	for n > 0 && syms[n-1] == 0 {
		n--
	}
	at := func(i int) uint32 {
		if i < len(syms) {
			return syms[i]
		}
		return 0
	}
	switch {
	case n <= 1:
		return "ONE_LEVEL"
	case n == 2:
		if keysym.IsLower(at(0)) && keysym.IsUpper(at(1)) {
			return "ALPHABETIC"
		}
		if keysym.IsKeypad(at(0)) || keysym.IsKeypad(at(1)) {
			return "KEYPAD"
		}
		return "TWO_LEVEL"
	default:
		if keysym.IsLower(at(0)) && keysym.IsUpper(at(1)) {
			if n >= 4 && keysym.IsLower(at(2)) && keysym.IsUpper(at(3)) {
				return "FOUR_LEVEL_ALPHABETIC"
			}
			return "FOUR_LEVEL_SEMIALPHABETIC"
		}
		if keysym.IsKeypad(at(0)) || keysym.IsKeypad(at(1)) {
			return "FOUR_LEVEL_KEYPAD"
		}
		return "FOUR_LEVEL"
	}
}

// effective adds the real-modifier mappings of virtual modifier bits.
func (km *Keymap) effective(mods uint32) uint32 {
	eff := mods
	for i := range km.vmodMap {
		if mods&(1<<(8+i)) != 0 {
			eff |= km.vmodMap[i]
		}
	}
	return eff
}

// KeySym returns the keysym produced by an XKB keycode (evdev code + 8)
// with the given effective modifier mask (wl_keyboard.modifiers
// depressed|latched|locked, xkbcommon modifier-index order) and group. It
// returns 0 (NoSymbol) for unknown keys and empty levels.
func (km *Keymap) KeySym(keycode uint32, mods uint32, grp uint32) uint32 {
	if km == nil {
		return 0
	}
	k := km.keys[keycode]
	if k == nil || len(k.groups) == 0 {
		return 0
	}
	g := k.groups[int(grp%uint32(len(k.groups)))]
	eff := km.effective(mods)
	level, consumed := g.typ.level(eff)
	if level >= len(g.syms) {
		return 0
	}
	ks := g.syms[level]
	if eff&modLock != 0 && consumed&modLock == 0 {
		_, ks = keysym.Case(ks)
	}
	return ks
}

// Repeats reports whether a key auto-repeats.
func (km *Keymap) Repeats(keycode uint32) bool {
	if km == nil {
		return false
	}
	k := km.keys[keycode]
	return k != nil && k.repeat
}

// ModIndex returns the xkbcommon-order index of a real ("Shift", "Lock",
// "Control", "Mod1".."Mod5") or virtual modifier name, or -1.
func (km *Keymap) ModIndex(name string) int {
	if b := realModBit(name); b >= 0 {
		return b
	}
	if km == nil {
		return -1
	}
	for i, v := range km.vmods {
		if strings.EqualFold(v, name) {
			return 8 + i
		}
	}
	return -1
}

// ModMask returns the resolved mask of a real or virtual modifier name:
// the real modifiers a virtual modifier is mapped to, or its own bit
// (1<<ModIndex) if it is not mapped. 0 if unknown.
func (km *Keymap) ModMask(name string) uint32 {
	i := km.ModIndex(name)
	switch {
	case i < 0:
		return 0
	case i < 8:
		return 1 << i
	}
	return km.vmodMap[i-8]
}

func (km *Keymap) mappedMask(name string) uint32 {
	i := km.ModIndex(name)
	if i < 8 || !km.vmodSet[i-8] {
		return 0
	}
	return km.vmodMap[i-8] &^ (modShift | modLock | modControl)
}

// Mods converts an effective modifier mask to DOM modifier flags.
func (km *Keymap) Mods(mods uint32) ptypes.Mods {
	var eff uint32 = mods
	var alt, meta, altgr, num uint32
	if km != nil {
		eff = km.effective(mods)
		alt = km.mappedMask("Alt")
		meta = km.mappedMask("Meta") | km.mappedMask("Super") | km.mappedMask("Hyper")
		altgr = km.mappedMask("LevelThree") | km.mappedMask("AltGr") | km.mappedMask("ModeSwitch")
		num = km.mappedMask("NumLock")
		// Unmapped virtual modifiers sent with their own bits still count.
		for _, n := range []struct {
			name string
			dst  *uint32
		}{{"Alt", &alt}, {"Meta", &meta}, {"Super", &meta}, {"Hyper", &meta},
			{"LevelThree", &altgr}, {"AltGr", &altgr}, {"ModeSwitch", &altgr}, {"NumLock", &num}} {
			if i := km.ModIndex(n.name); i >= 8 && !km.vmodSet[i-8] {
				*n.dst |= 1 << i
			}
		}
	}
	if alt&0xff == 0 {
		alt |= modMod1
	}
	if meta&0xff == 0 {
		meta |= modMod4
	}
	meta &^= alt
	if altgr&0xff == 0 {
		altgr |= modMod5
	}
	if num&0xff == 0 {
		num |= modMod2
	}
	var m ptypes.Mods
	if eff&modShift != 0 {
		m |= ptypes.ModShift
	}
	if eff&modControl != 0 {
		m |= ptypes.ModCtrl
	}
	if eff&modLock != 0 {
		m |= ptypes.ModCapsLock
	}
	if eff&alt != 0 {
		m |= ptypes.ModAlt
	}
	if eff&meta != 0 {
		m |= ptypes.ModMeta
	}
	if eff&altgr != 0 {
		m |= ptypes.ModAltGraph
	}
	if eff&num != 0 {
		m |= ptypes.ModNumLock
	}
	return m
}

// KeycodeFor returns the lowest keycode and a modifier mask producing ks
// in group 0 (for tests and fake compositors).
func (km *Keymap) KeycodeFor(ks uint32) (keycode uint32, mods uint32, ok bool) {
	if km == nil {
		return 0, 0, false
	}
	for _, kc := range km.codes {
		k := km.keys[kc]
		if len(k.groups) == 0 {
			continue
		}
		g := k.groups[0]
		cands := []uint32{0}
		for _, e := range g.typ.entries {
			cands = append(cands, e.mask)
		}
		for _, m := range cands {
			if km.KeySym(kc, m, 0) == ks {
				return kc, m, true
			}
		}
	}
	return 0, 0, false
}

// Keycodes returns the defined keycodes in ascending order.
func (km *Keymap) Keycodes() []uint32 {
	if km == nil {
		return nil
	}
	return append([]uint32(nil), km.codes...)
}
