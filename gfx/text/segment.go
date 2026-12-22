package text

import "browser/gfx/text/segment"

// Segmentation helpers re-exported from package segment (UAX #14 line
// breaking, UAX #29 grapheme/word boundaries, UAX #9 bidi).

type (
	Break            = segment.Break
	LineBreakOptions = segment.LineBreakOptions
	WordBreak        = segment.WordBreak
	BidiRun          = segment.BidiRun
	Direction        = segment.Direction
)

const (
	WordBreakNormal   = segment.WordBreakNormal
	WordBreakBreakAll = segment.WordBreakBreakAll
	WordBreakKeepAll  = segment.WordBreakKeepAll
	LTR               = segment.LTR
	RTL               = segment.RTL
	AutoDirection     = segment.Auto
)

// BreakOpportunities returns byte offsets where a line may break (before
// s[i]); len(s) is included.
func BreakOpportunities(s string) []int { return segment.BreakOpportunities(s) }

// LineBreaks returns soft and hard break opportunities with flags.
func LineBreaks(s string, opts LineBreakOptions) []Break { return segment.LineBreaks(s, opts) }

// GraphemeBoundaries returns extended grapheme cluster boundaries
// (including 0 and len(s)).
func GraphemeBoundaries(s string) []int { return segment.GraphemeBoundaries(s) }

// WordBoundaries returns UAX #29 word boundaries.
func WordBoundaries(s string) []int { return segment.WordBoundaries(s) }

// BidiParagraph resolves bidi embedding levels into runs.
func BidiParagraph(s string, base Direction) ([]BidiRun, uint8) {
	return segment.BidiParagraph(s, base)
}

// ReorderRuns returns the visual order of runs on one line.
func ReorderRuns(runs []BidiRun) []int { return segment.ReorderRuns(runs) }
