package ptypes

import (
	"fmt"
	"image"
)

// Optional input-method (IME) extension. Backends without input-method
// support never emit CompositionEvent and do not implement TextInput.
//
// Protocol: while the user composes text with an input method, the
// backend emits CompositionStart, then CompositionUpdate events carrying
// the whole current preedit string, then CompositionEnd (Text empty).
// The committed text is NOT carried by CompositionEnd: it is delivered
// right after it as an ordinary KeyEvent pair (Down with Key == Text ==
// the committed string, then the matching release), so applications that
// ignore composition events still receive IME input the same way they
// receive typed characters. An application that draws the preedit itself
// removes it on CompositionEnd and inserts the following KeyEvent text.

// CompositionKind distinguishes composition events.
type CompositionKind uint8

const (
	CompositionStart CompositionKind = iota
	CompositionUpdate
	CompositionEnd
)

func (k CompositionKind) String() string {
	switch k {
	case CompositionStart:
		return "start"
	case CompositionUpdate:
		return "update"
	case CompositionEnd:
		return "end"
	}
	return fmt.Sprintf("CompositionKind(%d)", uint8(k))
}

// CompositionEvent reports input-method composition (preedit) state.
// Text is the full preedit string for CompositionUpdate (possibly empty:
// the user deleted it) and empty otherwise. Cursor is the caret position
// within Text as a UTF-8 byte offset (0..len(Text)).
type CompositionEvent struct {
	Kind   CompositionKind
	Text   string
	Cursor int
}

func (CompositionEvent) isEvent() {}

// TextInput is optionally implemented by windows with input-method
// support (Windows: IMM32).
type TextInput interface {
	// SetTextInputRect tells the input method where the text caret is
	// (window coordinates, device pixels) so it can place its
	// composition and candidate windows next to it. Call it when an
	// editable element gains focus and whenever its caret moves.
	SetTextInputRect(r image.Rectangle)
	// SetPreeditInline(true) declares that the application draws the
	// preedit text itself from CompositionUpdate events; the backend then
	// hides the input method's own floating composition window. The
	// default (false) lets the input method show the preedit itself at
	// the text input rect; CompositionEvents are emitted either way.
	SetPreeditInline(on bool)
}
