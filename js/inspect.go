package js

import (
	"math"
	"strconv"
	"strings"
)

// Inspect renders a value for debugging output (console.log style). It
// never runs user code.
func Inspect(rt *Runtime, v Value) string {
	if v.kind == KindString {
		return v.str().GoString()
	}
	var b strings.Builder
	ins := &inspector{rt: rt, b: &b, seen: map[*Object]bool{}}
	ins.value(v, 0)
	return b.String()
}

type inspector struct {
	rt   *Runtime
	b    *strings.Builder
	seen map[*Object]bool
	n    int
}

func quoteInspect(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		q = "\""
	}
	r := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\t", "\\t", "\r", "\\r", q, "\\"+q)
	return q + r.Replace(s) + q
}

func isIdentName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r == '$' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func (ins *inspector) value(v Value, depth int) {
	b := ins.b
	ins.n++
	if ins.n > 10000 || b.Len() > 1<<20 {
		b.WriteString("...")
		return
	}
	switch v.kind {
	case KindUndefined:
		b.WriteString("undefined")
	case KindNull:
		b.WriteString("null")
	case KindBool:
		if v.num != 0 {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case KindNumber:
		if v.num == 0 && math.Signbit(v.num) {
			b.WriteString("-0")
		} else {
			b.WriteString(numberToString(v.num))
		}
	case KindBigInt:
		b.WriteString(v.big().String() + "n")
	case KindString:
		b.WriteString(quoteInspect(v.str().GoString()))
	case KindSymbol:
		b.WriteString(v.sym().String())
	case KindObject:
		ins.object(v.obj(), depth)
	default:
		b.WriteString("<internal>")
	}
}

func (ins *inspector) funcName(o *Object) string {
	if nv, ok := o.getOwnDataNoSide(wkey("name")); ok && nv.kind == KindString {
		return nv.str().GoString()
	}
	return ""
}

func (ins *inspector) object(o *Object, depth int) {
	b := ins.b
	if ins.seen[o] {
		b.WriteString("[Circular]")
		return
	}
	if o.isCallable() {
		name := ins.funcName(o)
		kind := "Function"
		if o.flags&ofClassCtor != 0 {
			kind = "class"
			if name == "" {
				b.WriteString("[class (anonymous)]")
			} else {
				b.WriteString("[class " + name + "]")
			}
			return
		}
		if name == "" {
			b.WriteString("[" + kind + " (anonymous)]")
		} else {
			b.WriteString("[" + kind + ": " + name + "]")
		}
		return
	}
	switch o.class {
	case classError:
		if st := ins.rt.errorStackString(o); st != "" {
			b.WriteString(st)
		} else {
			b.WriteString(ins.rt.describeValue(o.Value()))
		}
		return
	case classRegExp:
		if r, ok := o.internal.(*regexpObj); ok {
			b.WriteString("/" + escapeRegExpSource(r.source).GoString() + "/" + r.flags)
			return
		}
	case classDate:
		if o.primitive.kind == KindNumber {
			t := o.primitive.num
			if t != t {
				b.WriteString("Invalid Date")
			} else {
				b.WriteString(dateIsoString(t))
			}
			return
		}
	case classNumber, classBoolean, classString, classSymbol, classBigInt:
		b.WriteString("[" + strings.ToUpper(ins.classWord(o)[:1]) + ins.classWord(o)[1:] + ": ")
		ins.value(o.primitive, depth+1)
		b.WriteString("]")
		return
	case classProxy:
		b.WriteString("Proxy {}")
		return
	case classTypedArray:
		if ta := taOf(o); ta != nil {
			n := ta.length()
			b.WriteString(taInfos[ta.kind].name + "(" + strconv.Itoa(n) + ") [")
			for i := 0; i < n; i++ {
				if i >= 100 {
					b.WriteString(", ... " + strconv.Itoa(n-i) + " more items")
					break
				}
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(" ")
				ins.value(ta.get(i), depth+1)
			}
			if n > 0 {
				b.WriteString(" ")
			}
			b.WriteString("]")
			return
		}
	case classPromise:
		st, res := ins.rt.PromiseState(o)
		b.WriteString("Promise { ")
		switch st {
		case "pending":
			b.WriteString("<pending>")
		case "rejected":
			b.WriteString("<rejected> ")
			ins.value(res, depth+1)
		default:
			ins.value(res, depth+1)
		}
		b.WriteString(" }")
		return
	}
	if depth > 2 {
		if o.class == classArray {
			b.WriteString("[Array]")
		} else {
			b.WriteString("[Object]")
		}
		return
	}
	ins.seen[o] = true
	defer delete(ins.seen, o)

	if m, ok := o.internal.(*orderedMap); ok && (o.class == classMap || o.class == classSet) {
		if o.class == classMap {
			b.WriteString("Map(" + strconv.Itoa(m.size) + ") {")
		} else {
			b.WriteString("Set(" + strconv.Itoa(m.size) + ") {")
		}
		first := true
		for e := m.head.next; e != nil; e = e.next {
			if !first {
				b.WriteString(",")
			}
			first = false
			b.WriteString(" ")
			ins.value(e.key, depth+1)
			if o.class == classMap {
				b.WriteString(" => ")
				ins.value(e.val, depth+1)
			}
		}
		if !first {
			b.WriteString(" ")
		}
		b.WriteString("}")
		return
	}

	var keys []PropertyKey
	if o.ex == nil {
		keys = o.ordinaryOwnKeys()
	}
	if o.class == classArray {
		b.WriteString("[")
		n := int(o.alen)
		holes := 0
		count := 0
		flushHoles := func() {
			if holes > 0 {
				if count > 0 {
					b.WriteString(",")
				}
				b.WriteString(" <" + strconv.Itoa(holes) + " empty item")
				if holes > 1 {
					b.WriteString("s")
				}
				b.WriteString(">")
				count++
				holes = 0
			}
		}
		for i := 0; i < n; i++ {
			if count >= 100 {
				b.WriteString(", ... " + strconv.Itoa(n-i) + " more items")
				break
			}
			v, ok := o.getOwnDataNoSide(idxKey(uint32(i)))
			if !ok {
				holes++
				continue
			}
			flushHoles()
			if count > 0 {
				b.WriteString(",")
			}
			b.WriteString(" ")
			ins.value(v, depth+1)
			count++
		}
		flushHoles()
		for _, k := range keys {
			if _, isIdx := arrayIndex(k.name); (isIdx && k.sym == nil) || k.name == "length" && k.sym == nil {
				continue
			}
			if count > 0 {
				b.WriteString(",")
			}
			b.WriteString(" ")
			ins.prop(o, k, depth)
			count++
		}
		if count > 0 {
			b.WriteString(" ")
		}
		b.WriteString("]")
		return
	}
	prefix := ""
	if o.proto == nil {
		prefix = "[Object: null prototype] "
	} else if o.proto != ins.rt.objectProto {
		if c, ok := lookupDataNoSide(o.proto, wkey("constructor")); ok && c.kind == KindObject {
			if n := ins.funcName(c.obj()); n != "" && n != "Object" {
				prefix = n + " "
			}
		}
	}
	b.WriteString(prefix + "{")
	count := 0
	for _, k := range keys {
		d, ok := o.ordinaryGetOwn(k)
		if !ok || !d.Enumerable {
			continue
		}
		if count > 0 {
			b.WriteString(",")
		}
		if count >= 100 {
			b.WriteString(" ...")
			break
		}
		b.WriteString(" ")
		ins.prop(o, k, depth)
		count++
	}
	if count > 0 {
		b.WriteString(" ")
	}
	b.WriteString("}")
}

func (ins *inspector) classWord(o *Object) string {
	switch o.class {
	case classNumber:
		return "number"
	case classBoolean:
		return "boolean"
	case classString:
		return "string"
	case classSymbol:
		return "symbol"
	}
	return "bigInt"
}

func (ins *inspector) prop(o *Object, k PropertyKey, depth int) {
	b := ins.b
	if k.sym != nil {
		b.WriteString("[" + k.sym.String() + "]")
	} else if isIdentName(k.name) {
		b.WriteString(k.String())
	} else {
		b.WriteString(quoteInspect(k.String()))
	}
	b.WriteString(": ")
	d, _ := o.ordinaryGetOwn(k)
	if d.isAccessor() {
		switch {
		case d.Get.kind != KindUndefined && d.Set.kind != KindUndefined:
			b.WriteString("[Getter/Setter]")
		case d.Get.kind != KindUndefined:
			b.WriteString("[Getter]")
		default:
			b.WriteString("[Setter]")
		}
		return
	}
	ins.value(d.Value, depth+1)
}
