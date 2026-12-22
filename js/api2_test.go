package js

import "testing"

func TestNewConstructor(t *testing.T) {
	rt := New()
	proto := rt.NewObject()
	proto.DefineDataProperty("hello", String("hi"), true, false, true)
	var ctor *Object
	ctor = rt.NewConstructor("Thing", 1, func(rt *Runtime, this Value, args []Value, nt *Object) (Value, error) {
		if nt == nil {
			return String("called"), nil
		}
		p, err := rt.PrototypeFromNewTarget(nt, proto)
		if err != nil {
			return Undefined, err
		}
		o := rt.NewObject()
		o.SetPrototype(p)
		o.DefineDataProperty("arg", arg(args, 0), true, true, true)
		return o.Value(), nil
	})
	ctor.DefineDataProperty("prototype", proto.Value(), false, false, false)
	rt.Global().DefineDataProperty("Thing", ctor.Value(), true, false, true)
	v, err := rt.RunScript("t.js", `
		class Sub extends Thing { constructor(x) { super(x * 2) } m() { return this.arg } }
		var r = [];
		r.push(new Thing(1).arg, new Thing(1).hello, Thing(), new Sub(5).m(), new Sub(1) instanceof Thing,
			Reflect.construct(Thing, [7], Sub) instanceof Sub);
		r.join()`)
	if err != nil {
		t.Fatal(err)
	}
	if v.StringValue() != "1,hi,called,10,true,true" {
		t.Fatalf("got %q", v.StringValue())
	}
	if !ctor.IsConstructor() {
		t.Fatal("IsConstructor")
	}
	sub, _ := rt.RunScript("s.js", "Sub")
	r, err := rt.ConstructWithNewTarget(ctor.Value(), sub.Object(), Int(3))
	if err != nil || r.Object().Prototype() != mustGet(t, rt, sub.Object(), "prototype").Object() {
		t.Fatalf("ConstructWithNewTarget: %v %v", r, err)
	}
}

func mustGet(t *testing.T, rt *Runtime, o *Object, k string) Value {
	v, err := o.Get(rt, k)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAwaitInClassFieldArrow(t *testing.T) {
	rt := New()
	ok := []string{
		`class C1 { x = async e => { return await e } }`,
		`class C2 { x = async (e) => { return await e } }`,
		`class C3 { x = {task: async ([e, t]) => await e} }`,
		`class C4 { static x = async () => { await 1 } }`,
		`class C5 { x = function () { return arguments } }`,
		`class C6 { x = async () => { for await (const y of []) ; } }`,
	}
	for _, src := range ok {
		if _, err := rt.RunScript("ok.js", src); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
	bad := []string{
		`async function f() { class C { x = await 1 } }`,
		`class C { x = arguments }`,
		`class C { x = () => arguments }`,
		`class C { x = async () => arguments }`,
	}
	for _, src := range bad {
		if _, err := rt.RunScript("bad.js", src); err == nil {
			t.Errorf("%s: want SyntaxError", src)
		}
	}
}
