package css

import (
	"math"
	"reflect"
	"sort"
)

// InterpolateNumber linearly interpolates two numbers.
func InterpolateNumber(a, b, t float64) float64 { return a + (b-a)*t }

// InterpolateLength interpolates two computed lengths. Keyword lengths
// (auto, none, ...) interpolate discretely; mixed units produce calc().
func InterpolateLength(a, b Length, t float64) Length {
	if a.IsKeyword() || b.IsKeyword() {
		if a.Unit == b.Unit {
			if a.Unit == UnitFitContent && a.Calc == nil && b.Calc == nil {
				return a
			}
		}
		if t < 0.5 {
			return a
		}
		return b
	}
	if a.Unit == b.Unit && a.Unit != UnitCalc {
		return Length{Value: a.Value + (b.Value-a.Value)*t, Unit: a.Unit}
	}
	// treat zero as unitless-compatible
	if a.Unit != UnitCalc && b.Unit != UnitCalc {
		if a.Value == 0 && a.Unit != UnitPercent {
			a.Unit = b.Unit
			if a.Unit == b.Unit {
				return Length{Value: b.Value * t, Unit: b.Unit}
			}
		}
		if b.Value == 0 && b.Unit != UnitPercent {
			return Length{Value: a.Value * (1 - t), Unit: a.Unit}
		}
	}
	n := &CalcNode{Op: CalcSum, Args: []*CalcNode{
		{Op: CalcProduct, Args: []*CalcNode{lengthToCalc(a), {Op: CalcValue, Value: 1 - t, Unit: UnitNumber}}},
		{Op: CalcProduct, Args: []*CalcNode{lengthToCalc(b), {Op: CalcValue, Value: t, Unit: UnitNumber}}},
	}}
	lc := lengthCtx{fontSize: 16, rootFontSize: 16}
	s := n.simplify(&lc)
	if s.Op == CalcValue {
		return Length{Value: s.Value, Unit: s.Unit}
	}
	return Length{Unit: UnitCalc, Calc: s}
}

// InterpolateShadows interpolates shadow lists (padding the shorter list
// with transparent zero shadows). Mismatched inset flags interpolate
// discretely.
func InterpolateShadows(a, b []Shadow, t float64) []Shadow {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	out := make([]Shadow, n)
	for i := 0; i < n; i++ {
		var x, y Shadow
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if i >= len(a) {
			x = Shadow{Inset: y.Inset, Color: Transparent}
		}
		if i >= len(b) {
			y = Shadow{Inset: x.Inset, Color: Transparent}
		}
		if x.Inset != y.Inset {
			if t < 0.5 {
				return a
			}
			return b
		}
		out[i] = Shadow{
			OffsetX: InterpolateNumber(x.OffsetX, y.OffsetX, t),
			OffsetY: InterpolateNumber(x.OffsetY, y.OffsetY, t),
			Blur:    math.Max(0, InterpolateNumber(x.Blur, y.Blur, t)),
			Spread:  InterpolateNumber(x.Spread, y.Spread, t),
			Color:   InterpolateColor(x.Color, y.Color, t),
			Inset:   x.Inset,
		}
	}
	return out
}

// IsAnimatable reports whether the property interpolates smoothly (others
// animate discretely).
func IsAnimatable(name string) bool {
	d := lookupProp(name)
	if d == nil {
		return false
	}
	if d.isShorthand() {
		for _, id := range d.longhands {
			if propTable[id].animatable {
				return true
			}
		}
		return false
	}
	return d.animatable
}

// InterpolateProperty writes into out the value of the named longhand (or
// every longhand of a shorthand) interpolated between from and to at
// progress t. Non-interpolable values flip at t = 0.5. It returns false for
// unknown properties.
func InterpolateProperty(name string, from, to, out *ComputedStyle, t float64) bool {
	ensureInit()
	d := lookupProp(name)
	if d == nil || from == nil || to == nil || out == nil {
		return false
	}
	if d.isShorthand() {
		for _, id := range d.longhands {
			interpolateLonghand(propTable[id], from, to, out, t)
		}
		return true
	}
	interpolateLonghand(d, from, to, out, t)
	return true
}

func interpolateLonghand(d *propDef, from, to, out *ComputedStyle, t float64) {
	if d.ignored || d.field == nil {
		return
	}
	a, b := d.fieldOf(from), d.fieldOf(to)
	dst := d.fieldOf(out)
	if d.name == "visibility" {
		// visible wins while either endpoint is visible (0 < t < 1)
		va, vb := a.Interface().(Visibility), b.Interface().(Visibility)
		v := va
		switch {
		case t <= 0:
			v = va
		case t >= 1:
			v = vb
		case va == VisibilityVisible || vb == VisibilityVisible:
			v = VisibilityVisible
		default:
			if t >= 0.5 {
				v = vb
			}
		}
		dst.Set(reflect.ValueOf(v))
		return
	}
	if d.animatable {
		if v, ok := interpValue(a, b, t, 0); ok {
			dst.Set(v)
			return
		}
	}
	if t < 0.5 {
		dst.Set(a)
	} else {
		dst.Set(b)
	}
}

var (
	lengthType    = reflect.TypeOf(Length{})
	colorType     = reflect.TypeOf(Color{})
	transformType = reflect.TypeOf(TransformList{})
	shadowsType   = reflect.TypeOf([]Shadow{})
)

func interpValue(a, b reflect.Value, t float64, depth int) (reflect.Value, bool) {
	if depth > 8 || a.Type() != b.Type() {
		return reflect.Value{}, false
	}
	switch a.Type() {
	case lengthType:
		return reflect.ValueOf(InterpolateLength(a.Interface().(Length), b.Interface().(Length), t)), true
	case colorType:
		return reflect.ValueOf(InterpolateColor(a.Interface().(Color), b.Interface().(Color), t)), true
	case transformType:
		return reflect.ValueOf(InterpolateTransform(a.Interface().(TransformList), b.Interface().(TransformList), t, 0, 0)), true
	case shadowsType:
		return reflect.ValueOf(InterpolateShadows(a.Interface().([]Shadow), b.Interface().([]Shadow), t)), true
	}
	switch a.Kind() {
	case reflect.Float64, reflect.Float32:
		v := reflect.New(a.Type()).Elem()
		v.SetFloat(InterpolateNumber(a.Float(), b.Float(), t))
		return v, true
	case reflect.Int, reflect.Int32, reflect.Int64:
		v := reflect.New(a.Type()).Elem()
		v.SetInt(int64(math.Round(InterpolateNumber(float64(a.Int()), float64(b.Int()), t))))
		return v, true
	case reflect.Bool, reflect.Uint8, reflect.String, reflect.Int8:
		if a.Interface() == b.Interface() {
			return a, true
		}
		return reflect.Value{}, false
	case reflect.Struct:
		v := reflect.New(a.Type()).Elem()
		v.Set(a)
		for i := 0; i < a.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			x, ok := interpValue(a.Field(i), b.Field(i), t, depth+1)
			if !ok {
				return reflect.Value{}, false
			}
			f.Set(x)
		}
		return v, true
	case reflect.Array:
		v := reflect.New(a.Type()).Elem()
		for i := 0; i < a.Len(); i++ {
			x, ok := interpValue(a.Index(i), b.Index(i), t, depth+1)
			if !ok {
				return reflect.Value{}, false
			}
			v.Index(i).Set(x)
		}
		return v, true
	case reflect.Slice:
		if a.Len() != b.Len() {
			return reflect.Value{}, false
		}
		v := reflect.MakeSlice(a.Type(), a.Len(), a.Len())
		for i := 0; i < a.Len(); i++ {
			x, ok := interpValue(a.Index(i), b.Index(i), t, depth+1)
			if !ok {
				return reflect.Value{}, false
			}
			v.Index(i).Set(x)
		}
		return v, true
	}
	if reflect.DeepEqual(a.Interface(), b.Interface()) {
		return a, true
	}
	return reflect.Value{}, false
}

// AnimatableProperties lists every longhand that can be transitioned with
// "transition-property: all" (interpolable longhands).
func AnimatableProperties() []string {
	ensureInit()
	var out []string
	for _, d := range propTable[1:] {
		if !d.isShorthand() && d.animatable && !d.ignored {
			out = append(out, d.name)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// keyframes

// KeyframeEntry is one offset of a keyframes rule.
type KeyframeEntry struct {
	Offset   float64
	Keyframe *Keyframe
}

// Sorted returns the keyframes expanded per offset and sorted (stable
// for equal offsets, preserving source order).
func (r *KeyframesRule) Sorted() []KeyframeEntry {
	var out []KeyframeEntry
	for _, k := range r.Keyframes {
		for _, o := range k.Offsets {
			out = append(out, KeyframeEntry{Offset: o, Keyframe: k})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Offset < out[j].Offset })
	return out
}

// Properties lists the longhand names set by the keyframe.
func (k *Keyframe) Properties() []string {
	ensureInit()
	var out []string
	seen := map[PropID]bool{}
	for _, d := range k.parsed {
		if d.id == 0 || d.important || seen[d.id] {
			continue
		}
		seen[d.id] = true
		out = append(out, propTable[d.id].name)
	}
	return out
}

// TimingFunction returns the keyframe's animation-timing-function, if set.
func (k *Keyframe) TimingFunction() (TimingFunction, bool) {
	ensureInit()
	id := pid("animation-timing-function")
	for i := len(k.parsed) - 1; i >= 0; i-- {
		d := k.parsed[i]
		if d.id == id && d.global == gNone && d.pending == nil {
			if l, ok := d.value.([]TimingFunction); ok && len(l) > 0 {
				return l[0], true
			}
		}
	}
	return TimingFunction{}, false
}

// ApplyKeyframe returns base with the keyframe's declarations applied
// (computed against parent, the parent element's style). !important
// declarations in keyframes are ignored, as are animation-* properties.
func (e *Engine) ApplyKeyframe(base, parent *ComputedStyle, k *Keyframe) *ComputedStyle {
	e.ensureIndex()
	cs := base.Clone()
	if k == nil {
		return cs
	}
	isRoot := parent == nil
	if parent == nil {
		parent = initialStyle
	}
	wins := map[PropID]*propDecl{}
	var customs map[string]candidate
	for i := range k.parsed {
		d := &k.parsed[i]
		if d.important {
			continue
		}
		if d.id == 0 {
			if customs == nil {
				customs = map[string]candidate{}
			}
			customs[d.custom] = candidate{decl: d}
			continue
		}
		name := propTable[d.id].name
		if len(name) > 10 && name[:10] == "animation-" {
			continue
		}
		id := d.id
		if ld := logicalDefs[id]; ld != nil && int(base.WritingMode) < 5 && int(base.Direction) < 2 {
			id = ld.phys[int(base.WritingMode)*2+int(base.Direction)]
		}
		wins[id] = d
	}
	if customs != nil {
		cs.Custom = e.computeCustom(cs.Custom, parent, customs)
	}
	cx := &computeCtx{cs: cs, parent: parent, env: &e.media, baseURL: e.BaseURL, isRoot: isRoot}
	cx.dark = e.media.PrefersDark && cs.ColorScheme.HasDark()
	cx.lc = lengthCtx{fontSize: cs.FontSize, rootFontSize: cs.RootFontSize(), lineHeight: cs.LineHeightPx(),
		rootLineHeight: cs.rootLineHeightPx(), vw: e.media.Width, vh: e.media.Height,
		vertical: cs.WritingMode != WritingModeHorizontalTb}
	budget := maxVarBudget
	for _, d := range propsByPriority() {
		decl, ok := wins[d.id]
		if !ok {
			continue
		}
		e.apply(d, decl, cs, parent, cx, &budget)
		switch d.name {
		case "font-size":
			if cs.fontSizeKW > 0 {
				f := cs.fontSizeFactor
				if f == 0 {
					f = 1
				}
				cs.FontSize = keywordFontSize(int(cs.fontSizeKW), isMonospaceOnly(cs.FontFamily)) * f
			}
			cx.lc.fontSize = cs.FontSize
		case "line-height":
			cx.lc.lineHeight = cs.LineHeightPx()
		}
	}
	finalizeColors(cs)
	return cs
}
