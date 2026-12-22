package canvas

// Error is an exception raised by a canvas method. Name is a DOMException
// name ("IndexSizeError", "InvalidStateError", "SyntaxError",
// "NotSupportedError", "SecurityError") or an ECMAScript error type
// ("RangeError", "TypeError") that the JS bindings should throw instead.
type Error struct {
	Name    string
	Message string
}

func (e *Error) Error() string {
	if e.Message == "" {
		return e.Name
	}
	return e.Name + ": " + e.Message
}

// Is makes errors.Is(err, ErrIndexSize) etc. match by name.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Name == e.Name
}

// IsDOMException reports whether the bindings should throw a DOMException
// (as opposed to a native RangeError/TypeError).
func (e *Error) IsDOMException() bool {
	return e.Name != "RangeError" && e.Name != "TypeError"
}

// Sentinel errors for errors.Is comparisons.
var (
	ErrIndexSize    = &Error{Name: "IndexSizeError"}
	ErrInvalidState = &Error{Name: "InvalidStateError"}
	ErrSyntax       = &Error{Name: "SyntaxError"}
	ErrNotSupported = &Error{Name: "NotSupportedError"}
	ErrSecurity     = &Error{Name: "SecurityError"}
	ErrRange        = &Error{Name: "RangeError"}
	ErrType         = &Error{Name: "TypeError"}
)

func newErr(kind *Error, msg string) error { return &Error{Name: kind.Name, Message: msg} }
