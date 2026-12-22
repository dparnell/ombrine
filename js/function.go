package js

type funcKind uint8

const (
	fkNative funcKind = iota
	fkClosure
	fkBound
	fkProxy
)

type nativeFn func(rt *Runtime, this Value, args []Value, newTarget *Object) (Value, error)

// NativeFunc is the signature of Go functions callable from JS.
type NativeFunc func(rt *Runtime, this Value, args []Value) (Value, error)

type funcData struct {
	kind        funcKind
	native      nativeFn
	code        *FuncCode
	env         *Env
	home        *Object
	fields      *Object // class instance field initializer
	lexFunc     *Object // arrows: enclosing non-arrow function
	boundTarget *Object
	boundThis   Value
	boundArgs   []Value
	plain       bool // closure callable inline by the VM
	hostClass   *Class
}

func arg(args []Value, i int) Value {
	if i < len(args) {
		return args[i]
	}
	return Undefined
}

// newNativeFunc creates a builtin function object.
func (rt *Runtime) newNativeFunc(name string, length int, fn nativeFn) *Object {
	rt.alloc(allocObject)
	o := &Object{shape: rt.emptyShape, proto: rt.functionProto, class: classFunction, flags: ofCallable}
	o.fn = &funcData{kind: fkNative, native: fn}
	o.addSlot(wkey("length"), pConfigurable, Int(length))
	o.addSlot(wkey("name"), pConfigurable, wstr(name))
	return o
}

// newNativeCtor creates a builtin constructor with a prototype object.
func (rt *Runtime) newNativeCtor(name string, length int, fn nativeFn, proto *Object) *Object {
	o := rt.newNativeFunc(name, length, fn)
	o.flags |= ofConstructor
	if proto != nil {
		o.addSlot(wkey("prototype"), 0, proto.Value())
		proto.setOwn(wkey("constructor"), o.Value(), pWritable|pConfigurable)
	}
	return o
}

// NewFunction creates a JS function backed by a Go function.
func (rt *Runtime) NewFunction(name string, length int, fn NativeFunc) *Object {
	return rt.newNativeFunc(name, length, rt.wrapNative(fn))
}

// defineMethod installs a non-enumerable builtin method.
func (rt *Runtime) defineMethod(o *Object, name string, length int, fn nativeFn) *Object {
	f := rt.newNativeFunc(name, length, fn)
	o.setOwn(wkey(name), f.Value(), pWritable|pConfigurable)
	return f
}

func (rt *Runtime) defineMethodSym(o *Object, sym *Symbol, name string, length int, fn nativeFn) *Object {
	f := rt.newNativeFunc(name, length, fn)
	o.setOwn(SymKey(sym), f.Value(), pWritable|pConfigurable)
	return f
}

func (rt *Runtime) defineGetter(o *Object, name string, fn nativeFn) {
	g := rt.newNativeFunc("get "+name, 0, fn)
	o.setOwnAccessor(wkey(name), g, nil, pConfigurable)
}

func (rt *Runtime) defineGetterSym(o *Object, sym *Symbol, name string, fn nativeFn) {
	g := rt.newNativeFunc("get "+name, 0, fn)
	o.setOwnAccessor(SymKey(sym), g, nil, pConfigurable)
}

func (rt *Runtime) defineAccessorPair(o *Object, name string, get, set nativeFn) {
	g := rt.newNativeFunc("get "+name, 0, get)
	var s *Object
	if set != nil {
		s = rt.newNativeFunc("set "+name, 1, set)
	}
	o.setOwnAccessor(wkey(name), g, s, pConfigurable)
}

// makeClosure instantiates a compiled function.
func (rt *Runtime) makeClosure(code *FuncCode, env *Env, creator *Object) *Object {
	rt.alloc(allocClosure)
	proto := rt.functionProto
	switch {
	case code.isGen && code.isAsync:
		proto = rt.asyncGeneratorFunctionProto
	case code.isGen:
		proto = rt.generatorFunctionProto
	case code.isAsync:
		proto = rt.asyncFunctionProto
	}
	o := &Object{shape: rt.emptyShape, proto: proto, class: classFunction, flags: ofCallable}
	fd := &funcData{kind: fkClosure, code: code, env: env}
	fd.plain = !code.isGen && !code.isAsync && !code.isClassCtor
	if code.isArrow && creator != nil {
		if creator.fn != nil && creator.fn.code != nil && creator.fn.code.isArrow {
			fd.lexFunc = creator.fn.lexFunc
		} else {
			fd.lexFunc = creator
		}
	}
	o.fn = fd
	o.addSlot(wkey("length"), pConfigurable, Int(code.length))
	o.addSlot(wkey("name"), pConfigurable, wstr(code.name))
	isCtor := code.kind == 0 && !code.isArrow && !code.isGen && !code.isAsync
	if code.isClassCtor {
		isCtor = true
		o.flags |= ofClassCtor
	}
	if isCtor {
		o.flags |= ofConstructor
		if !code.isClassCtor {
			p := rt.newObjectProto(rt.objectProto)
			p.addSlot(wkey("constructor"), pWritable|pConfigurable, o.Value())
			o.addSlot(wkey("prototype"), pWritable, p.Value())
		}
	} else if code.isGen {
		gp := rt.generatorProto
		if code.isAsync {
			gp = rt.asyncGeneratorProto
		}
		p := rt.newObjectProto(gp)
		o.addSlot(wkey("prototype"), pWritable, p.Value())
	}
	return o
}

// setFunctionName implements SetFunctionName on a fresh function.
func (rt *Runtime) setFunctionName(f *Object, k PropertyKey, prefix string) {
	var name *jsString
	if k.sym != nil {
		if k.sym.desc == nil {
			name = emptyString
		} else {
			b := newStringBuilder()
			b.appendASCII("[")
			b.appendStr(k.sym.desc)
			b.appendASCII("]")
			name = b.String()
		}
	} else {
		name = newFlatString(k.name)
	}
	if prefix != "" {
		name = concatStrings(newFlatString(prefix+" "), name)
	}
	if s := f.shape.lookup(wkey("name")); s >= 0 {
		f.slots[s] = strVal(name)
		return
	}
	f.setOwn(wkey("name"), strVal(name), pConfigurable)
}

// enterCall increments the call depth, checking limits and interrupts.
func (rt *Runtime) enterCall() error {
	rt.callDepth++
	if rt.callDepth > rt.maxCallDepth {
		rt.callDepth--
		return rt.rangeError("Maximum call stack size exceeded")
	}
	if rt.interruptFlag.Load() != 0 {
		if err := rt.checkInterrupt(); err != nil {
			rt.callDepth--
			return err
		}
	}
	return nil
}

// enterNative charges one level of Go recursion inside a native (a walker
// descending into a nested value, as JSON.stringify and flat do) to the
// call depth; leaveNative must follow on every path. A walker's own depth
// limit is not enough: script called from deep inside the walk (toJSON, a
// getter, a reviver) can start another walk, and so on for every level of
// re-entry the VM allows, multiplying the limits until the Go stack
// overflows, which is fatal. The call depth is the one budget they share.
func (rt *Runtime) enterNative() error {
	if rt.callDepth >= rt.maxCallDepth {
		return rt.rangeError("Maximum call stack size exceeded")
	}
	rt.callDepth++
	return nil
}

func (rt *Runtime) leaveNative() { rt.callDepth-- }

// call implements Call(F, this, args).
func (rt *Runtime) call(fn *Object, this Value, args []Value) (Value, error) {
	fd := fn.fn
	if fd == nil || fn.flags&ofCallable == 0 {
		return Undefined, rt.typeError("%s is not a function", rt.describeValue(fn.Value()))
	}
	switch fd.kind {
	case fkNative:
		if err := rt.enterCall(); err != nil {
			return Undefined, err
		}
		inNative, inflight := rt.mem.inNative, rt.mem.inflight
		rt.mem.inNative = true
		v, err := fd.native(rt, this, args, nil)
		rt.mem.inNative, rt.mem.inflight = inNative, inflight
		rt.callDepth--
		return v, err
	case fkClosure:
		code := fd.code
		if code.isClassCtor {
			return Undefined, rt.typeError("Class constructor %s cannot be invoked without 'new'", code.name)
		}
		if code.isGen {
			return rt.startGenerator(fn, this, args)
		}
		if code.isAsync {
			return rt.startAsync(fn, this, args)
		}
		return rt.vm.callClosure(fn, this, args, nil, false)
	case fkBound:
		if err := rt.enterCall(); err != nil {
			return Undefined, err
		}
		defer func() { rt.callDepth-- }()
		all := make([]Value, 0, len(fd.boundArgs)+len(args))
		all = append(all, fd.boundArgs...)
		all = append(all, args...)
		return rt.call(fd.boundTarget, fd.boundThis, all)
	case fkProxy:
		return rt.proxyCall(fn, this, args)
	}
	return Undefined, rt.typeError("not a function")
}

// callValue calls v if callable.
func (rt *Runtime) callValue(v Value, this Value, args []Value) (Value, error) {
	if v.kind != KindObject || !v.obj().isCallable() {
		return Undefined, rt.typeError("%s is not a function", rt.describeValue(v))
	}
	return rt.call(v.obj(), this, args)
}

// construct implements Construct(F, args, newTarget).
func (rt *Runtime) construct(fn *Object, args []Value, newTarget *Object) (Value, error) {
	if !fn.isConstructor() {
		return Undefined, rt.typeError("%s is not a constructor", rt.describeValue(fn.Value()))
	}
	if newTarget == nil {
		newTarget = fn
	}
	fd := fn.fn
	switch fd.kind {
	case fkNative:
		if err := rt.enterCall(); err != nil {
			return Undefined, err
		}
		inNative, inflight := rt.mem.inNative, rt.mem.inflight
		rt.mem.inNative = true
		v, err := fd.native(rt, Undefined, args, newTarget)
		rt.mem.inNative, rt.mem.inflight = inNative, inflight
		rt.callDepth--
		return v, err
	case fkClosure:
		code := fd.code
		if code.isDerived {
			return rt.vm.callClosure(fn, empty, args, newTarget, true)
		}
		this, err := rt.ordinaryCreateFromCtor(newTarget, rt.objectProto, classObject)
		if err != nil {
			return Undefined, err
		}
		if fd.fields != nil {
			if _, err := rt.call(fd.fields, this.Value(), nil); err != nil {
				return Undefined, err
			}
		}
		return rt.vm.callClosure(fn, this.Value(), args, newTarget, true)
	case fkBound:
		if err := rt.enterCall(); err != nil {
			return Undefined, err
		}
		defer func() { rt.callDepth-- }()
		all := make([]Value, 0, len(fd.boundArgs)+len(args))
		all = append(all, fd.boundArgs...)
		all = append(all, args...)
		if newTarget == fn {
			newTarget = fd.boundTarget
		}
		return rt.construct(fd.boundTarget, all, newTarget)
	case fkProxy:
		return rt.proxyConstruct(fn, args, newTarget)
	}
	return Undefined, rt.typeError("not a constructor")
}

// boundFunction implements BoundFunctionCreate.
func (rt *Runtime) boundFunction(target *Object, this Value, args []Value) (*Object, error) {
	proto, err := target.getPrototypeOf(rt)
	if err != nil {
		return nil, err
	}
	rt.alloc(allocObject)
	o := &Object{shape: rt.emptyShape, proto: proto, class: classFunction, flags: ofCallable}
	if target.isConstructor() {
		o.flags |= ofConstructor
	}
	o.fn = &funcData{kind: fkBound, boundTarget: target, boundThis: this, boundArgs: append([]Value(nil), args...)}
	return o, nil
}
