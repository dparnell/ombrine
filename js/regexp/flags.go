package regexp

import "strings"

// Flags holds the parsed RegExp flags.
type Flags struct {
	Global, IgnoreCase, Multiline, DotAll, Unicode, UnicodeSets, Sticky, HasIndices bool
}

// ParseFlags parses a JS flags string such as "gimsuyvd". Unknown or
// repeated flags, and the combination of 'u' with 'v', are errors.
func ParseFlags(s string) (Flags, error) {
	var f Flags
	for _, c := range s {
		var p *bool
		switch c {
		case 'd':
			p = &f.HasIndices
		case 'g':
			p = &f.Global
		case 'i':
			p = &f.IgnoreCase
		case 'm':
			p = &f.Multiline
		case 's':
			p = &f.DotAll
		case 'u':
			p = &f.Unicode
		case 'v':
			p = &f.UnicodeSets
		case 'y':
			p = &f.Sticky
		default:
			return Flags{}, &SyntaxError{Message: "Invalid flags supplied to RegExp constructor '" + s + "'"}
		}
		if *p {
			return Flags{}, &SyntaxError{Message: "Invalid flags supplied to RegExp constructor '" + s + "'"}
		}
		*p = true
	}
	if f.Unicode && f.UnicodeSets {
		return Flags{}, &SyntaxError{Message: "Invalid flags supplied to RegExp constructor '" + s + "'"}
	}
	return f, nil
}

// String returns the canonical flags string ("dgimsuvy" order), as used by
// RegExp.prototype.flags.
func (f Flags) String() string {
	var b strings.Builder
	if f.HasIndices {
		b.WriteByte('d')
	}
	if f.Global {
		b.WriteByte('g')
	}
	if f.IgnoreCase {
		b.WriteByte('i')
	}
	if f.Multiline {
		b.WriteByte('m')
	}
	if f.DotAll {
		b.WriteByte('s')
	}
	if f.Unicode {
		b.WriteByte('u')
	}
	if f.UnicodeSets {
		b.WriteByte('v')
	}
	if f.Sticky {
		b.WriteByte('y')
	}
	return b.String()
}
