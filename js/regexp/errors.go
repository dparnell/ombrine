package regexp

import "errors"

// SyntaxError is returned by Compile for malformed patterns. The JS engine
// should convert it into a SyntaxError object using Error().
type SyntaxError struct {
	Message string // short reason, e.g. "Nothing to repeat"
	Pattern string // the pattern source (may be empty)
	Flags   string
}

func (e *SyntaxError) Error() string {
	if e.Pattern == "" && e.Flags == "" {
		return e.Message
	}
	return "Invalid regular expression: /" + e.Pattern + "/" + e.Flags + ": " + e.Message
}

var (
	// ErrStepLimit is returned when a match exceeds the step budget
	// (catastrophic backtracking protection).
	ErrStepLimit = errors.New("regexp: step limit exceeded")
	// ErrBacktrackLimit is returned when the backtracking stack would grow
	// beyond its memory bound.
	ErrBacktrackLimit = errors.New("regexp: backtrack stack limit exceeded")
	// ErrInterrupted is returned when the interrupt hook or context aborts
	// a match.
	ErrInterrupted = errors.New("regexp: match interrupted")
	// ErrInputTooLong is returned for inputs longer than MaxInputLength.
	ErrInputTooLong = errors.New("regexp: input too long")
)
