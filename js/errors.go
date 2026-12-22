package js

import (
	"fmt"
	"strings"

	"browser/js/syntax"
)

// ErrorKind selects a native error constructor.
type ErrorKind int

const (
	GenericError ErrorKind = iota // Error
	TypeError
	RangeError
	ReferenceError
	SyntaxErrorKind
	EvalError
	URIError
	AggregateError
	numErrorKinds
)

var errorKindNames = [...]string{"Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError", "AggregateError"}

func (k ErrorKind) String() string {
	if k >= 0 && int(k) < len(errorKindNames) {
		return errorKindNames[k]
	}
	return "Error"
}

// Exception is a thrown JavaScript value.
type Exception struct {
	Value Value
	Stack string
	msg   string
}

func (e *Exception) Error() string {
	if e.msg != "" {
		return e.msg
	}
	return "Uncaught exception"
}

// SyntaxError is returned by RunScript (and compile functions) when the
// source fails to parse. Value holds the equivalent JS SyntaxError object.
type SyntaxError struct {
	Msg   string
	File  string
	Line  int
	Col   int
	Value Value
}

func (e *SyntaxError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("SyntaxError: %s (%s:%d:%d)", e.Msg, e.File, e.Line, e.Col)
	}
	return fmt.Sprintf("SyntaxError: %s (line %d:%d)", e.Msg, e.Line, e.Col)
}

// InterruptedError is returned when a script was terminated by Interrupt,
// a time limit, or the memory limit. It cannot be caught by scripts and
// does not run finally blocks.
type InterruptedError struct {
	Reason any
}

func (e *InterruptedError) Error() string {
	return fmt.Sprintf("script terminated: %v", e.Reason)
}

// isCatchable reports whether err may be caught by script handlers.
func isCatchable(err error) bool {
	_, ok := err.(*Exception)
	return ok
}

// exceptionMessage renders an error value without running user code.
func (rt *Runtime) describeValue(v Value) string {
	switch v.kind {
	case KindObject:
		o := v.obj()
		if o.class == classError {
			name := "Error"
			if nv, ok := lookupDataNoSide(o, wkey("name")); ok && nv.kind == KindString {
				name = nv.str().GoString()
			}
			msg := ""
			if mv, ok := lookupDataNoSide(o, wkey("message")); ok && mv.kind == KindString {
				msg = mv.str().GoString()
			}
			if msg == "" {
				return name
			}
			return name + ": " + msg
		}
		if o.isCallable() {
			return "function"
		}
		if o.class == classArray {
			return "[object Array]"
		}
		return "[object Object]"
	case KindString:
		return v.str().GoString()
	case KindSymbol:
		return v.sym().String()
	}
	s, _ := rt.toStringNoSide(v)
	return s
}

func lookupDataNoSide(o *Object, k PropertyKey) (Value, bool) {
	for depth := 0; o != nil && depth < 100; depth++ {
		if o.ex != nil {
			return Undefined, false
		}
		if v, ok := o.getOwnDataNoSide(k); ok {
			return v, true
		}
		if o.shape.lookup(k) >= 0 {
			return Undefined, false
		}
		o = o.proto
	}
	return Undefined, false
}

func (rt *Runtime) toStringNoSide(v Value) (string, bool) {
	switch v.kind {
	case KindUndefined:
		return "undefined", true
	case KindNull:
		return "null", true
	case KindBool:
		if v.num != 0 {
			return "true", true
		}
		return "false", true
	case KindNumber:
		return numberToString(v.num), true
	case KindString:
		return v.str().GoString(), true
	case KindBigInt:
		return v.big().String(), true
	}
	return "", false
}

// makeException wraps a thrown value.
func (rt *Runtime) makeException(v Value) *Exception {
	e := &Exception{Value: v}
	e.msg = rt.describeValue(v)
	if v.kind == KindObject && v.obj().class == classError {
		e.Stack = rt.errorStackString(v.obj())
	}
	if e.Stack == "" {
		e.Stack = e.msg + "\n" + rt.captureStack(0)
	}
	return e
}

// Throw returns an error that throws v into script.
func (rt *Runtime) Throw(v Value) error { return rt.makeException(v) }

// NewError creates a throwable error of the given kind.
func (rt *Runtime) NewError(kind ErrorKind, format string, args ...any) error {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	if kind < 0 || kind >= numErrorKinds {
		kind = GenericError
	}
	o := rt.newErrorObject(kind, msg)
	return rt.makeException(o.Value())
}

func (rt *Runtime) typeError(format string, args ...any) error {
	return rt.NewError(TypeError, format, args...)
}

func (rt *Runtime) rangeError(format string, args ...any) error {
	return rt.NewError(RangeError, format, args...)
}

func (rt *Runtime) referenceError(format string, args ...any) error {
	return rt.NewError(ReferenceError, format, args...)
}

// newErrorObject creates an Error instance with message and stack.
func (rt *Runtime) newErrorObject(kind ErrorKind, msg string) *Object {
	o := rt.newObjectProto(rt.errorProtos[kind])
	o.class = classError
	o.setOwn(wkey("message"), String(msg), pWritable|pConfigurable)
	rt.attachStack(o)
	return o
}

// errorTrace holds the call stack captured when an Error was created; the
// "stack" accessor on Error.prototype renders it lazily.
type errorTrace struct {
	trace string
}

func (rt *Runtime) attachStack(o *Object) {
	o.internal = &errorTrace{trace: rt.captureStack(0)}
}

// errorStackString renders the stack of an error object without running
// user code.
func (rt *Runtime) errorStackString(o *Object) string {
	if st, ok := o.getOwnDataNoSide(wkey("stack")); ok && st.kind == KindString {
		return st.str().GoString()
	}
	if t, ok := o.internal.(*errorTrace); ok {
		head := rt.describeValue(o.Value())
		if t.trace == "" {
			return head
		}
		return head + "\n" + t.trace
	}
	return ""
}

func (rt *Runtime) syntaxErrorFrom(e *syntax.Error) *SyntaxError {
	o := rt.newErrorObject(SyntaxErrorKind, e.Msg)
	return &SyntaxError{Msg: e.Msg, File: e.File, Line: e.Line, Col: e.Col, Value: o.Value()}
}

// syntaxErrorException converts a parse error into a throwable JS SyntaxError.
func (rt *Runtime) syntaxErrorException(err error) error {
	switch e := err.(type) {
	case *syntax.Error:
		if e == syntax.ErrInterrupted {
			return rt.compileInterrupted()
		}
		msg := e.Msg
		return rt.NewError(SyntaxErrorKind, "%s", msg)
	case *SyntaxError:
		return rt.makeException(e.Value)
	}
	return err
}

// captureStack renders the current JS call stack.
func (rt *Runtime) captureStack(skip int) string {
	var sb strings.Builder
	n := 0
	for i := len(rt.vm.frames) - 1; i >= 0 && n < 50; i-- {
		f := rt.vm.frames[i]
		if f.code == nil {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		name := f.code.name
		if name == "" {
			name = "<anonymous>"
		}
		line, col := f.code.position(f.pc)
		file := ""
		if f.code.source != nil {
			file = f.code.source.Name
		}
		if f.code.isTopLevel {
			fmt.Fprintf(&sb, "    at %s:%d:%d\n", file, line, col)
		} else {
			fmt.Fprintf(&sb, "    at %s (%s:%d:%d)\n", name, file, line, col)
		}
		n++
	}
	return strings.TrimRight(sb.String(), "\n")
}
