package dom

import "errors"

// DOMException is the Go representation of a WebIDL DOMException. Name is
// the exception name ("HierarchyRequestError", ...); the JS binding layer
// converts it to a real DOMException object.
type DOMException struct {
	Name    string
	Message string
}

func (e *DOMException) Error() string {
	if e.Message == "" {
		return e.Name
	}
	return e.Name + ": " + e.Message
}

// Is makes errors.Is(err, ErrHierarchyRequest) etc. match by name.
func (e *DOMException) Is(target error) bool {
	t, ok := target.(*DOMException)
	return ok && t.Name == e.Name && t.Message == ""
}

// Code returns the legacy DOMException code for the name (0 if none).
func (e *DOMException) Code() int { return exceptionCodes[e.Name] }

var exceptionCodes = map[string]int{
	"IndexSizeError":             1,
	"HierarchyRequestError":      3,
	"WrongDocumentError":         4,
	"InvalidCharacterError":      5,
	"NoModificationAllowedError": 7,
	"NotFoundError":              8,
	"NotSupportedError":          9,
	"InUseAttributeError":        10,
	"InvalidStateError":          11,
	"SyntaxError":                12,
	"InvalidModificationError":   13,
	"NamespaceError":             14,
	"InvalidAccessError":         15,
	"TypeMismatchError":          17,
	"SecurityError":              18,
	"NetworkError":               19,
	"AbortError":                 20,
	"URLMismatchError":           21,
	"QuotaExceededError":         22,
	"TimeoutError":               23,
	"InvalidNodeTypeError":       24,
	"DataCloneError":             25,
}

// Sentinel errors usable with errors.Is.
var (
	ErrIndexSize             = &DOMException{Name: "IndexSizeError"}
	ErrHierarchyRequest      = &DOMException{Name: "HierarchyRequestError"}
	ErrWrongDocument         = &DOMException{Name: "WrongDocumentError"}
	ErrInvalidCharacter      = &DOMException{Name: "InvalidCharacterError"}
	ErrNoModificationAllowed = &DOMException{Name: "NoModificationAllowedError"}
	ErrNotFound              = &DOMException{Name: "NotFoundError"}
	ErrNotSupported          = &DOMException{Name: "NotSupportedError"}
	ErrInUseAttribute        = &DOMException{Name: "InUseAttributeError"}
	ErrInvalidState          = &DOMException{Name: "InvalidStateError"}
	ErrSyntax                = &DOMException{Name: "SyntaxError"}
	ErrInvalidModification   = &DOMException{Name: "InvalidModificationError"}
	ErrNamespace             = &DOMException{Name: "NamespaceError"}
	ErrInvalidNodeType       = &DOMException{Name: "InvalidNodeTypeError"}
)

func newErr(name, msg string) error { return &DOMException{Name: name, Message: msg} }

// ExceptionName returns the DOMException name of err, or "" if err is not a DOMException.
func ExceptionName(err error) string {
	var de *DOMException
	if errors.As(err, &de) {
		return de.Name
	}
	return ""
}
