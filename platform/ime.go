package platform

import "browser/platform/internal/ptypes"

// Optional input-method extension (see ptypes.CompositionEvent for the
// protocol). Implemented by platform/windows.
type (
	CompositionEvent = ptypes.CompositionEvent
	CompositionKind  = ptypes.CompositionKind
	TextInput        = ptypes.TextInput
)

const (
	CompositionStart  = ptypes.CompositionStart
	CompositionUpdate = ptypes.CompositionUpdate
	CompositionEnd    = ptypes.CompositionEnd
)
