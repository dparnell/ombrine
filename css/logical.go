package css

// Flow-relative (logical) properties (CSS Logical Properties 1). Each
// logical longhand is parsed like its physical counterparts and wins or
// loses in the cascade on its own; Engine.build then maps the winner onto
// the physical property selected by the element's computed direction and
// writing-mode, where it competes with the physical declarations by
// cascade order (§4 "logical property groups").

type logicalKind uint8

const (
	lkSide   logicalKind = iota // pattern contains %s for top/right/bottom/left
	lkSize                      // width/height pair
	lkCorner                    // border-*-radius
	lkAxis                      // overflow-x/y
)

type logicalDef struct {
	kind    logicalKind
	pattern string     // lkSide: "margin-%s"; lkSize: "" / "min-" / "max-"; lkAxis: "overflow-"
	a, b    uint8      // lkSide: side (0 block-start, 1 block-end, 2 inline-start, 3 inline-end); lkSize/lkAxis: 0 block, 1 inline; lkCorner: a block side, b inline side
	phys    [10]PropID // per writing mode (5) x direction (2)
}

var logicalDefs = map[PropID]*logicalDef{}

// logicalIDs lists the logical longhands in registration order.
var logicalIDs []PropID

// physicalSide returns the physical side ("top", "right", "bottom",
// "left") of a flow-relative side.
func physicalSide(side uint8, wm WritingMode, dir Direction) string {
	rtl := dir == DirectionRtl
	switch wm {
	case WritingModeVerticalRl, WritingModeSidewaysRl:
		switch side {
		case 0:
			return "right"
		case 1:
			return "left"
		case 2:
			return pick(rtl, "bottom", "top")
		}
		return pick(rtl, "top", "bottom")
	case WritingModeVerticalLr:
		switch side {
		case 0:
			return "left"
		case 1:
			return "right"
		case 2:
			return pick(rtl, "bottom", "top")
		}
		return pick(rtl, "top", "bottom")
	case WritingModeSidewaysLr:
		switch side {
		case 0:
			return "left"
		case 1:
			return "right"
		case 2:
			return pick(rtl, "top", "bottom")
		}
		return pick(rtl, "bottom", "top")
	}
	switch side {
	case 0:
		return "top"
	case 1:
		return "bottom"
	case 2:
		return pick(rtl, "right", "left")
	}
	return pick(rtl, "left", "right")
}

func pick(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

func (ld *logicalDef) physicalName(wm WritingMode, dir Direction) string {
	vertical := wm != WritingModeHorizontalTb
	switch ld.kind {
	case lkSide:
		return sprintfSide(ld.pattern, physicalSide(ld.a, wm, dir))
	case lkSize:
		// inline size is the width in horizontal writing modes
		if (ld.a == 1) != vertical {
			return ld.pattern + "width"
		}
		return ld.pattern + "height"
	case lkAxis:
		if (ld.a == 1) != vertical {
			return ld.pattern + "x"
		}
		return ld.pattern + "y"
	case lkCorner:
		s1, s2 := physicalSide(ld.a, wm, dir), physicalSide(ld.b, wm, dir)
		if s1 == "left" || s1 == "right" {
			s1, s2 = s2, s1
		}
		return "border-" + s1 + "-" + s2 + "-radius"
	}
	return ""
}

func sprintfSide(pattern, side string) string {
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] == '%' && pattern[i+1] == 's' {
			return pattern[:i] + side + pattern[i+2:]
		}
	}
	return pattern
}

func regLogical(name string, ld *logicalDef) {
	ref := ld.physicalName(WritingModeHorizontalTb, DirectionLtr)
	pd := propByName[ref]
	if pd == nil {
		panic("css: no physical property " + ref + " for " + name)
	}
	d := longhand(name, pd.inherited, pd.initial, "", pd.parse, nil)
	d.animatable = pd.animatable
	for wm := 0; wm < 5; wm++ {
		for dir := 0; dir < 2; dir++ {
			ld.phys[wm*2+dir] = pid(ld.physicalName(WritingMode(wm), Direction(dir)))
		}
	}
	logicalDefs[d.id] = ld
	logicalIDs = append(logicalIDs, d.id)
}

func defineLogical() {
	sides := []string{"block-start", "block-end", "inline-start", "inline-end"}
	for i, s := range sides {
		regLogical("margin-"+s, &logicalDef{kind: lkSide, pattern: "margin-%s", a: uint8(i)})
		regLogical("padding-"+s, &logicalDef{kind: lkSide, pattern: "padding-%s", a: uint8(i)})
		regLogical("inset-"+s, &logicalDef{kind: lkSide, pattern: "%s", a: uint8(i)})
		for _, x := range []string{"width", "style", "color"} {
			regLogical("border-"+s+"-"+x, &logicalDef{kind: lkSide, pattern: "border-%s-" + x, a: uint8(i)})
		}
		if propByName["scroll-margin-top"] != nil {
			regLogical("scroll-margin-"+s, &logicalDef{kind: lkSide, pattern: "scroll-margin-%s", a: uint8(i)})
		}
		if propByName["scroll-padding-top"] != nil {
			regLogical("scroll-padding-"+s, &logicalDef{kind: lkSide, pattern: "scroll-padding-%s", a: uint8(i)})
		}
	}
	for _, p := range []string{"", "min-", "max-"} {
		regLogical(p+"block-size", &logicalDef{kind: lkSize, pattern: p, a: 0})
		regLogical(p+"inline-size", &logicalDef{kind: lkSize, pattern: p, a: 1})
	}
	regLogical("overflow-block", &logicalDef{kind: lkAxis, pattern: "overflow-", a: 0})
	regLogical("overflow-inline", &logicalDef{kind: lkAxis, pattern: "overflow-", a: 1})
	for _, c := range []struct {
		name string
		a, b uint8
	}{{"start-start", 0, 2}, {"start-end", 0, 3}, {"end-start", 1, 2}, {"end-end", 1, 3}} {
		regLogical("border-"+c.name+"-radius", &logicalDef{kind: lkCorner, a: c.a, b: c.b})
	}
}

// LogicalToPhysical returns the physical property a logical property
// name maps to for the given writing mode and direction ("" if name is
// not a logical longhand).
func LogicalToPhysical(name string, wm WritingMode, dir Direction) string {
	d := lookupProp(name)
	if d == nil {
		return ""
	}
	ld := logicalDefs[d.id]
	if ld == nil || int(wm) >= 5 || int(dir) >= 2 {
		return ""
	}
	return PropertyName(ld.phys[int(wm)*2+int(dir)])
}

// mapLogical moves the cascade winners of logical longhands onto their
// physical properties for cs's direction and writing mode. The later
// declaration in cascade order wins between a logical and a physical one.
func (e *Engine) mapLogical(cs *ComputedStyle) {
	wm, dir := int(cs.WritingMode), int(cs.Direction)
	if wm >= 5 {
		wm = 0
	}
	if dir >= 2 {
		dir = 0
	}
	for _, lid := range logicalIDs {
		lw := &e.winners[lid]
		if !lw.set {
			continue
		}
		pidp := logicalDefs[lid].phys[wm*2+dir]
		pw := &e.winners[pidp]
		if !pw.set {
			e.touched = append(e.touched, pidp)
			pw.set = true
			pw.cand = lw.cand
			continue
		}
		if !lw.cand.key.less(pw.cand.key) {
			pw.cand = lw.cand
		}
	}
}
