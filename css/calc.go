package css

import (
	"math"
	"strings"
)

// CalcOp is the operation of a CalcNode.
type CalcOp uint8

const (
	CalcValue CalcOp = iota // leaf: Value with Unit
	CalcSum
	CalcProduct
	CalcNegate
	CalcInvert
	CalcMin
	CalcMax
	CalcClamp // Args: min (nil = none), val, max (nil = none)
	CalcRound // Mode; Args: A, B
	CalcMod
	CalcRem
	CalcAbs
	CalcSign
	CalcSin
	CalcCos
	CalcTan
	CalcAsin
	CalcAcos
	CalcAtan
	CalcAtan2
	CalcPow
	CalcSqrt
	CalcHypot
	CalcLog
	CalcExp
	CalcClampNonNeg // max(0, x): range clamping for non-negative properties
)

// Rounding strategies for CalcRound.
const (
	RoundNearest = iota
	RoundUp
	RoundDown
	RoundToZero
)

// CalcNode is a math-function expression tree. In computed values the
// leaves are px and % only.
type CalcNode struct {
	Op    CalcOp
	Value float64
	Unit  Unit
	Mode  int
	Args  []*CalcNode
}

func (n *CalcNode) hasPercent() bool {
	if n == nil {
		return false
	}
	if n.Op == CalcValue {
		return n.Unit == UnitPercent
	}
	for _, a := range n.Args {
		if a.hasPercent() {
			return true
		}
	}
	return false
}

// hasRelative reports leaves needing context (font/viewport units or %).
func (n *CalcNode) hasRelative() bool {
	if n == nil {
		return false
	}
	if n.Op == CalcValue {
		if n.Unit == UnitPercent {
			return true
		}
		_, abs := canonicalFactor(n.Unit)
		return !abs
	}
	for _, a := range n.Args {
		if a.hasRelative() {
			return true
		}
	}
	return false
}

// Eval evaluates a computed calc expression with the given percentage base.
func (n *CalcNode) Eval(pctBase float64) float64 {
	var c lengthCtx
	c.fontSize, c.rootFontSize = 16, 16
	return n.eval(&c, pctBase)
}

func (n *CalcNode) eval(c *lengthCtx, base float64) float64 {
	if n == nil {
		return math.NaN()
	}
	arg := func(i int) float64 {
		if i < len(n.Args) && n.Args[i] != nil {
			return n.Args[i].eval(c, base)
		}
		return math.NaN()
	}
	switch n.Op {
	case CalcValue:
		if n.Unit == UnitPercent {
			return n.Value * base / 100
		}
		v, ok := c.toCanonical(n.Value, n.Unit)
		if !ok {
			return n.Value
		}
		return v
	case CalcSum:
		s := 0.0
		for i := range n.Args {
			s += arg(i)
		}
		return s
	case CalcProduct:
		p := 1.0
		for i := range n.Args {
			p *= arg(i)
		}
		return p
	case CalcNegate:
		return -arg(0)
	case CalcInvert:
		return 1 / arg(0)
	case CalcMin:
		m := math.Inf(1)
		for i := range n.Args {
			v := arg(i)
			if math.IsNaN(v) {
				return v
			}
			m = math.Min(m, v)
		}
		return m
	case CalcMax:
		m := math.Inf(-1)
		for i := range n.Args {
			v := arg(i)
			if math.IsNaN(v) {
				return v
			}
			m = math.Max(m, v)
		}
		return m
	case CalcClamp:
		v := arg(1)
		if n.Args[2] != nil {
			v = math.Min(v, arg(2))
		}
		if n.Args[0] != nil {
			v = math.Max(v, arg(0))
		}
		return v
	case CalcClampNonNeg:
		v := arg(0)
		if v < 0 {
			return 0
		}
		return v
	}
	vals := make([]float64, len(n.Args))
	for i := range n.Args {
		vals[i] = arg(i)
	}
	return evalMathOp(n.Op, n.Mode, vals, false)
}

func evalMathOp(op CalcOp, mode int, v []float64, angleArgDeg bool) float64 {
	get := func(i int) float64 {
		if i < len(v) {
			return v[i]
		}
		return math.NaN()
	}
	a := get(0)
	toRad := func(x float64) float64 {
		if angleArgDeg {
			return x * math.Pi / 180
		}
		return x
	}
	switch op {
	case CalcRound:
		b := 1.0
		if len(v) > 1 {
			b = v[1]
		}
		if b == 0 {
			return math.NaN()
		}
		if math.IsInf(a, 0) {
			if math.IsInf(b, 0) {
				return math.NaN()
			}
			return a
		}
		if math.IsInf(b, 0) {
			switch mode {
			case RoundUp:
				if a > 0 {
					return math.Inf(1)
				}
				return 0
			case RoundDown:
				if a < 0 {
					return math.Inf(-1)
				}
				return 0
			}
			return 0
		}
		q := a / b
		switch mode {
		case RoundUp:
			return math.Ceil(q) * b
		case RoundDown:
			return math.Floor(q) * b
		case RoundToZero:
			return math.Trunc(q) * b
		}
		lo := math.Floor(q)
		if q-lo >= 0.5 {
			return (lo + 1) * b
		}
		return lo * b
	case CalcMod:
		b := get(1)
		if b == 0 || math.IsInf(a, 0) {
			return math.NaN()
		}
		if math.IsInf(b, 0) {
			if (a < 0) != (b < 0) && a != 0 {
				return math.NaN()
			}
			return a
		}
		return a - b*math.Floor(a/b)
	case CalcRem:
		b := get(1)
		if b == 0 || math.IsInf(a, 0) {
			return math.NaN()
		}
		if math.IsInf(b, 0) {
			return a
		}
		return math.Mod(a, b)
	case CalcAbs:
		return math.Abs(a)
	case CalcSign:
		switch {
		case a > 0:
			return 1
		case a < 0:
			return -1
		}
		return a
	case CalcSin:
		return math.Sin(toRad(a))
	case CalcCos:
		return math.Cos(toRad(a))
	case CalcTan:
		return math.Tan(toRad(a))
	case CalcAsin:
		return math.Asin(a) * 180 / math.Pi
	case CalcAcos:
		return math.Acos(a) * 180 / math.Pi
	case CalcAtan:
		return math.Atan(a) * 180 / math.Pi
	case CalcAtan2:
		return math.Atan2(a, get(1)) * 180 / math.Pi
	case CalcPow:
		return math.Pow(a, get(1))
	case CalcSqrt:
		return math.Sqrt(a)
	case CalcHypot:
		s := 0.0
		for _, x := range v {
			s += x * x
		}
		return math.Sqrt(s)
	case CalcLog:
		if len(v) > 1 {
			return math.Log(a) / math.Log(v[1])
		}
		return math.Log(a)
	case CalcExp:
		return math.Exp(a)
	}
	return math.NaN()
}

// simplify converts leaves to canonical units (px, deg, s, hz, dppx) using c
// and folds every subtree that contains no percentage.
func (n *CalcNode) simplify(c *lengthCtx) *CalcNode {
	if n == nil {
		return nil
	}
	if n.Op == CalcValue {
		if n.Unit == UnitPercent || n.Unit == UnitNumber || n.Unit == UnitFr {
			return n
		}
		v, ok := c.toCanonical(n.Value, n.Unit)
		if !ok {
			return n
		}
		return &CalcNode{Op: CalcValue, Value: v, Unit: canonicalUnit(n.Unit.cat())}
	}
	args := make([]*CalcNode, len(n.Args))
	allValues := true
	for i, a := range n.Args {
		args[i] = a.simplify(c)
		if args[i] != nil && (args[i].Op != CalcValue || args[i].Unit == UnitPercent) {
			allValues = false
		}
	}
	out := &CalcNode{Op: n.Op, Mode: n.Mode, Args: args}
	if allValues {
		return foldValues(out)
	}
	if n.Op == CalcSum {
		// combine px and % terms: px + %
		px, pct := 0.0, 0.0
		var others []*CalcNode
		hasPx, hasPct := false, false
		for _, a := range args {
			switch {
			case a.Op == CalcValue && a.Unit == UnitPercent:
				pct += a.Value
				hasPct = true
			case a.Op == CalcValue:
				px += a.Value
				hasPx = true
			default:
				others = append(others, a)
			}
		}
		var res []*CalcNode
		if hasPct {
			res = append(res, &CalcNode{Op: CalcValue, Value: pct, Unit: UnitPercent})
		}
		if hasPx {
			res = append(res, &CalcNode{Op: CalcValue, Value: px, Unit: UnitPx})
		}
		res = append(res, others...)
		if len(res) == 1 {
			return res[0]
		}
		out.Args = res
	}
	if n.Op == CalcProduct {
		// product of a single percentage/sum and numbers: distribute numbers
		k := 1.0
		var rest []*CalcNode
		for _, a := range args {
			if a.Op == CalcValue && a.Unit == UnitNumber {
				k *= a.Value
			} else {
				rest = append(rest, a)
			}
		}
		if len(rest) == 1 && rest[0].Op == CalcValue {
			return &CalcNode{Op: CalcValue, Value: rest[0].Value * k, Unit: rest[0].Unit}
		}
	}
	return out
}

// foldValues evaluates an op whose args are all canonical values (no %).
func foldValues(n *CalcNode) *CalcNode {
	unit := UnitNumber
	vals := make([]float64, len(n.Args))
	for i, a := range n.Args {
		if a == nil {
			vals[i] = math.NaN()
			continue
		}
		vals[i] = a.Value
		if a.Unit != UnitNumber && unit == UnitNumber {
			unit = a.Unit
		}
	}
	res := &CalcNode{Op: CalcValue}
	switch n.Op {
	case CalcSum:
		s := 0.0
		for _, v := range vals {
			s += v
		}
		res.Value, res.Unit = s, unit
	case CalcProduct:
		p := 1.0
		nonNum := 0
		for i, v := range vals {
			p *= v
			if n.Args[i].Unit != UnitNumber && !n.Args[i].invertedUnit() {
				nonNum++
			}
		}
		res.Value = p
		res.Unit = productUnit(n.Args)
	case CalcNegate:
		res.Value, res.Unit = -vals[0], n.Args[0].Unit
	case CalcInvert:
		res.Value, res.Unit = 1/vals[0], n.Args[0].Unit
		res.Mode = invertedFlag
	case CalcMin, CalcMax, CalcClamp, CalcClampNonNeg:
		tmp := &CalcNode{Op: n.Op, Args: n.Args}
		var lc lengthCtx
		res.Value, res.Unit = tmp.eval(&lc, 0), unit
	case CalcSign, CalcSin, CalcCos, CalcTan:
		res.Value = evalMathOp(n.Op, n.Mode, vals, unit == UnitDeg)
		res.Unit = UnitNumber
	case CalcAsin, CalcAcos, CalcAtan, CalcAtan2:
		res.Value = evalMathOp(n.Op, n.Mode, vals, false)
		res.Unit = UnitDeg
	case CalcPow, CalcSqrt, CalcLog, CalcExp:
		res.Value, res.Unit = evalMathOp(n.Op, n.Mode, vals, false), UnitNumber
	default:
		res.Value, res.Unit = evalMathOp(n.Op, n.Mode, vals, false), unit
	}
	return res
}

const invertedFlag = 1

func (n *CalcNode) invertedUnit() bool { return n.Op == CalcValue && n.Mode == invertedFlag }

// productUnit determines the unit of a folded product: X * number = X,
// X * (1/X) = number.
func productUnit(args []*CalcNode) Unit {
	var num, den Unit = UnitNumber, UnitNumber
	for _, a := range args {
		if a.Unit == UnitNumber {
			continue
		}
		if a.invertedUnit() {
			den = a.Unit
		} else {
			num = a.Unit
		}
	}
	if num != UnitNumber && den == num {
		return UnitNumber
	}
	return num
}

// String serializes the expression as a calc() function.
func (n *CalcNode) String() string {
	if n == nil {
		return ""
	}
	if n.Op == CalcValue {
		return "calc(" + n.inner() + ")"
	}
	switch n.Op {
	case CalcSum, CalcProduct, CalcNegate, CalcInvert:
		return "calc(" + n.inner() + ")"
	case CalcClampNonNeg:
		if len(n.Args) == 1 {
			return n.Args[0].String()
		}
	}
	return n.inner()
}

func (n *CalcNode) inner() string {
	if n == nil {
		return "none"
	}
	switch n.Op {
	case CalcValue:
		return FormatNumber(n.Value) + n.Unit.String()
	case CalcSum:
		var b strings.Builder
		for i, a := range n.Args {
			s := a.inner()
			if i > 0 {
				if a.Op == CalcNegate {
					b.WriteString(" - ")
					s = a.Args[0].inner()
				} else if a.Op == CalcValue && a.Value < 0 {
					b.WriteString(" - ")
					s = FormatNumber(-a.Value) + a.Unit.String()
				} else {
					b.WriteString(" + ")
				}
			}
			if a.Op == CalcSum {
				s = "(" + s + ")"
			}
			b.WriteString(s)
		}
		return b.String()
	case CalcProduct:
		var b strings.Builder
		for i, a := range n.Args {
			s := a.inner()
			if a.Op == CalcSum {
				s = "(" + s + ")"
			}
			if i > 0 {
				if a.Op == CalcInvert {
					b.WriteString(" / ")
					s = a.Args[0].inner()
					if a.Args[0].Op == CalcSum || a.Args[0].Op == CalcProduct {
						s = "(" + s + ")"
					}
				} else {
					b.WriteString(" * ")
				}
			}
			b.WriteString(s)
		}
		return b.String()
	case CalcNegate:
		return "-1 * " + n.Args[0].inner()
	case CalcInvert:
		return "1 / " + n.Args[0].inner()
	case CalcClampNonNeg:
		return n.Args[0].inner()
	}
	names := map[CalcOp]string{CalcMin: "min", CalcMax: "max", CalcClamp: "clamp", CalcRound: "round",
		CalcMod: "mod", CalcRem: "rem", CalcAbs: "abs", CalcSign: "sign", CalcSin: "sin", CalcCos: "cos",
		CalcTan: "tan", CalcAsin: "asin", CalcAcos: "acos", CalcAtan: "atan", CalcAtan2: "atan2",
		CalcPow: "pow", CalcSqrt: "sqrt", CalcHypot: "hypot", CalcLog: "log", CalcExp: "exp"}
	parts := make([]string, 0, len(n.Args)+1)
	if n.Op == CalcRound && n.Mode != RoundNearest {
		parts = append(parts, [...]string{"nearest", "up", "down", "to-zero"}[n.Mode])
	}
	for _, a := range n.Args {
		parts = append(parts, a.inner())
	}
	return names[n.Op] + "(" + strings.Join(parts, ", ") + ")"
}

// ---------------------------------------------------------------------------
// parsing

type calcParser struct {
	vars map[string]float64 // relative color channel keywords
}

// parseCalcFunc parses a math function component value.
func parseCalcFunc(fn *ComponentValue, vars map[string]float64) (*CalcNode, unitCat, bool) {
	cp := &calcParser{vars: vars}
	return cp.function(fn)
}

func (cp *calcParser) function(fn *ComponentValue) (*CalcNode, unitCat, bool) {
	name := asciiLower(fn.Value)
	args := splitCommas(fn.Children)
	sumArgs := func() ([]*CalcNode, unitCat, bool) {
		var nodes []*CalcNode
		cat := catInvalid
		for _, a := range args {
			n, c, ok := cp.sum(trimWS(a))
			if !ok {
				return nil, 0, false
			}
			if cat == catInvalid {
				cat = c
			} else if cat, ok = unifyCat(cat, c); !ok {
				return nil, 0, false
			}
			nodes = append(nodes, n)
		}
		return nodes, cat, len(nodes) > 0
	}
	switch name {
	case "calc", "-webkit-calc", "-moz-calc":
		if len(args) != 1 {
			return nil, 0, false
		}
		return cp.sum(trimWS(args[0]))
	case "min", "max", "hypot":
		nodes, cat, ok := sumArgs()
		if !ok {
			return nil, 0, false
		}
		op := map[string]CalcOp{"min": CalcMin, "max": CalcMax, "hypot": CalcHypot}[name]
		return &CalcNode{Op: op, Args: nodes}, cat, true
	case "clamp":
		if len(args) != 3 {
			return nil, 0, false
		}
		var nodes [3]*CalcNode
		cat := catInvalid
		for i, a := range args {
			a = trimWS(a)
			if (i == 0 || i == 2) && len(a) == 1 && a[0].Type == IdentToken && strings.EqualFold(a[0].Value, "none") {
				continue
			}
			n, c, ok := cp.sum(a)
			if !ok {
				return nil, 0, false
			}
			if cat == catInvalid {
				cat = c
			} else if cat, ok = unifyCat(cat, c); !ok {
				return nil, 0, false
			}
			nodes[i] = n
		}
		return &CalcNode{Op: CalcClamp, Args: nodes[:]}, cat, true
	case "round":
		mode := RoundNearest
		if len(args) > 0 {
			a := trimWS(args[0])
			if len(a) == 1 && a[0].Type == IdentToken {
				switch asciiLower(a[0].Value) {
				case "nearest":
					mode = RoundNearest
					args = args[1:]
				case "up":
					mode = RoundUp
					args = args[1:]
				case "down":
					mode = RoundDown
					args = args[1:]
				case "to-zero":
					mode = RoundToZero
					args = args[1:]
				}
			}
		}
		if len(args) < 1 || len(args) > 2 {
			return nil, 0, false
		}
		nodes, cat, ok := sumArgs()
		if !ok {
			return nil, 0, false
		}
		if len(nodes) == 1 {
			nodes = append(nodes, &CalcNode{Op: CalcValue, Value: 1, Unit: canonicalUnit(cat)})
		}
		return &CalcNode{Op: CalcRound, Mode: mode, Args: nodes}, cat, true
	case "mod", "rem", "atan2":
		if len(args) != 2 {
			return nil, 0, false
		}
		nodes, cat, ok := sumArgs()
		if !ok {
			return nil, 0, false
		}
		op := map[string]CalcOp{"mod": CalcMod, "rem": CalcRem, "atan2": CalcAtan2}[name]
		if op == CalcAtan2 {
			return &CalcNode{Op: op, Args: nodes}, catAngle, true
		}
		return &CalcNode{Op: op, Args: nodes}, cat, true
	case "abs", "sign", "sin", "cos", "tan", "asin", "acos", "atan", "sqrt", "exp":
		if len(args) != 1 {
			return nil, 0, false
		}
		n, cat, ok := cp.sum(trimWS(args[0]))
		if !ok {
			return nil, 0, false
		}
		switch name {
		case "abs":
			return &CalcNode{Op: CalcAbs, Args: []*CalcNode{n}}, cat, true
		case "sign":
			return &CalcNode{Op: CalcSign, Args: []*CalcNode{n}}, catNumber, true
		case "sin", "cos", "tan":
			if cat != catNumber && cat != catAngle {
				return nil, 0, false
			}
			op := map[string]CalcOp{"sin": CalcSin, "cos": CalcCos, "tan": CalcTan}[name]
			return &CalcNode{Op: op, Args: []*CalcNode{n}}, catNumber, true
		case "asin", "acos", "atan":
			if cat != catNumber {
				return nil, 0, false
			}
			op := map[string]CalcOp{"asin": CalcAsin, "acos": CalcAcos, "atan": CalcAtan}[name]
			return &CalcNode{Op: op, Args: []*CalcNode{n}}, catAngle, true
		default:
			if cat != catNumber {
				return nil, 0, false
			}
			op := map[string]CalcOp{"sqrt": CalcSqrt, "exp": CalcExp}[name]
			return &CalcNode{Op: op, Args: []*CalcNode{n}}, catNumber, true
		}
	case "pow", "log":
		if len(args) < 1 || len(args) > 2 || (name == "pow" && len(args) != 2) {
			return nil, 0, false
		}
		nodes, cat, ok := sumArgs()
		if !ok || cat != catNumber {
			return nil, 0, false
		}
		op := CalcPow
		if name == "log" {
			op = CalcLog
		}
		return &CalcNode{Op: op, Args: nodes}, catNumber, true
	}
	return nil, 0, false
}

func unifyCat(a, b unitCat) (unitCat, bool) {
	if a == b {
		return a, true
	}
	isLP := func(c unitCat) bool { return c == catLength || c == catPercent || c == catLengthPercent }
	if isLP(a) && isLP(b) {
		return catLengthPercent, true
	}
	// percentages also combine with angles/times in contexts that allow it;
	// we only support length-percentage mixing.
	return 0, false
}

// sum parses <calc-sum>.
func (cp *calcParser) sum(v []ComponentValue) (*CalcNode, unitCat, bool) {
	if len(v) == 0 {
		return nil, 0, false
	}
	// split on top-level + / - delims surrounded by whitespace
	var terms [][]ComponentValue
	var signs []bool // true = minus
	start := 0
	neg := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c.Type == DelimToken && (c.Value == "+" || c.Value == "-") {
			if i == 0 || i == len(v)-1 || v[i-1].Type != WhitespaceToken || v[i+1].Type != WhitespaceToken {
				return nil, 0, false
			}
			terms = append(terms, trimWS(v[start:i]))
			signs = append(signs, neg)
			neg = c.Value == "-"
			start = i + 1
		}
	}
	terms = append(terms, trimWS(v[start:]))
	signs = append(signs, neg)
	var nodes []*CalcNode
	cat := catInvalid
	for i, t := range terms {
		n, c, ok := cp.product(t)
		if !ok {
			return nil, 0, false
		}
		if cat == catInvalid {
			cat = c
		} else if cat, ok = unifyCat(cat, c); !ok {
			return nil, 0, false
		}
		if signs[i] {
			n = &CalcNode{Op: CalcNegate, Args: []*CalcNode{n}}
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 1 {
		return nodes[0], cat, true
	}
	return &CalcNode{Op: CalcSum, Args: nodes}, cat, true
}

// product parses <calc-product>.
func (cp *calcParser) product(v []ComponentValue) (*CalcNode, unitCat, bool) {
	if len(v) == 0 {
		return nil, 0, false
	}
	var nodes []*CalcNode
	cat := catNumber
	expectValue := true
	divide := false
	var numCats, denCats []unitCat
	for i := 0; i < len(v); i++ {
		c := &v[i]
		if c.Type == WhitespaceToken {
			continue
		}
		if expectValue {
			n, nc, ok := cp.value(c)
			if !ok {
				return nil, 0, false
			}
			if divide {
				n = &CalcNode{Op: CalcInvert, Args: []*CalcNode{n}}
				if nc != catNumber {
					denCats = append(denCats, nc)
				}
			} else if nc != catNumber {
				numCats = append(numCats, nc)
			}
			nodes = append(nodes, n)
			expectValue = false
			continue
		}
		if c.Delim('*') {
			divide = false
		} else if c.Delim('/') {
			divide = true
		} else {
			return nil, 0, false
		}
		expectValue = true
	}
	if expectValue {
		return nil, 0, false
	}
	// type resolution: allow at most one non-number in numerator, and a
	// denominator only cancelling a matching numerator type.
	switch {
	case len(numCats) == 0 && len(denCats) == 0:
		cat = catNumber
	case len(numCats) == 1 && len(denCats) == 0:
		cat = numCats[0]
	case len(numCats) == 1 && len(denCats) == 1 && (numCats[0] == denCats[0] || (numCats[0] != catLengthPercent && denCats[0] != catLengthPercent && numCats[0] != catPercent && denCats[0] != catPercent && false)):
		if numCats[0] == catPercent || numCats[0] == catLengthPercent {
			return nil, 0, false
		}
		cat = catNumber
	default:
		return nil, 0, false
	}
	if len(nodes) == 1 {
		return nodes[0], cat, true
	}
	return &CalcNode{Op: CalcProduct, Args: nodes}, cat, true
}

// value parses <calc-value>.
func (cp *calcParser) value(c *ComponentValue) (*CalcNode, unitCat, bool) {
	switch c.Type {
	case NumberToken:
		return &CalcNode{Op: CalcValue, Value: c.Num, Unit: UnitNumber}, catNumber, true
	case PercentageToken:
		return &CalcNode{Op: CalcValue, Value: c.Num, Unit: UnitPercent}, catPercent, true
	case DimensionToken:
		u, ok := unitNames[asciiLower(c.Unit)]
		if !ok {
			return nil, 0, false
		}
		cat := u.cat()
		if cat == catFlex || cat == catKeyword {
			return nil, 0, false
		}
		return &CalcNode{Op: CalcValue, Value: c.Num, Unit: u}, cat, true
	case IdentToken:
		name := asciiLower(c.Value)
		if cp.vars != nil {
			if v, ok := cp.vars[name]; ok {
				return &CalcNode{Op: CalcValue, Value: v, Unit: UnitNumber}, catNumber, true
			}
		}
		switch name {
		case "e":
			return &CalcNode{Op: CalcValue, Value: math.E}, catNumber, true
		case "pi":
			return &CalcNode{Op: CalcValue, Value: math.Pi}, catNumber, true
		case "infinity":
			return &CalcNode{Op: CalcValue, Value: math.Inf(1)}, catNumber, true
		case "-infinity":
			return &CalcNode{Op: CalcValue, Value: math.Inf(-1)}, catNumber, true
		case "nan":
			return &CalcNode{Op: CalcValue, Value: math.NaN()}, catNumber, true
		}
		return nil, 0, false
	case LeftParenToken:
		return cp.sum(trimWS(c.Children))
	case FunctionToken:
		if !isMathFunction(c.Value) {
			return nil, 0, false
		}
		return cp.function(c)
	}
	return nil, 0, false
}
