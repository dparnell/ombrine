package js

// Symbol is a JavaScript symbol.
type Symbol struct {
	desc       *jsString // nil means undefined description
	registered bool      // created by Symbol.for
}

// Description returns the symbol's description ("" if undefined).
func (s *Symbol) Description() string {
	if s == nil || s.desc == nil {
		return ""
	}
	return s.desc.GoString()
}

func (s *Symbol) String() string { return "Symbol(" + s.Description() + ")" }

func (s *Symbol) descriptiveString() *jsString {
	b := newStringBuilder()
	b.appendASCII("Symbol(")
	if s.desc != nil {
		b.appendStr(s.desc)
	}
	b.appendASCII(")")
	return b.String()
}

// Well-known symbols are shared by all runtimes (they are immutable).
var (
	SymIterator           = &Symbol{desc: newFlatString("Symbol.iterator")}
	SymAsyncIterator      = &Symbol{desc: newFlatString("Symbol.asyncIterator")}
	SymHasInstance        = &Symbol{desc: newFlatString("Symbol.hasInstance")}
	SymToPrimitive        = &Symbol{desc: newFlatString("Symbol.toPrimitive")}
	SymToStringTag        = &Symbol{desc: newFlatString("Symbol.toStringTag")}
	SymSpecies            = &Symbol{desc: newFlatString("Symbol.species")}
	SymIsConcatSpreadable = &Symbol{desc: newFlatString("Symbol.isConcatSpreadable")}
	SymUnscopables        = &Symbol{desc: newFlatString("Symbol.unscopables")}
	SymMatch              = &Symbol{desc: newFlatString("Symbol.match")}
	SymMatchAll           = &Symbol{desc: newFlatString("Symbol.matchAll")}
	SymReplace            = &Symbol{desc: newFlatString("Symbol.replace")}
	SymSearch             = &Symbol{desc: newFlatString("Symbol.search")}
	SymSplit              = &Symbol{desc: newFlatString("Symbol.split")}
)

var wellKnownSymbols = []struct {
	name string
	sym  *Symbol
}{
	{"iterator", SymIterator}, {"asyncIterator", SymAsyncIterator}, {"hasInstance", SymHasInstance},
	{"toPrimitive", SymToPrimitive}, {"toStringTag", SymToStringTag}, {"species", SymSpecies},
	{"isConcatSpreadable", SymIsConcatSpreadable}, {"unscopables", SymUnscopables},
	{"match", SymMatch}, {"matchAll", SymMatchAll}, {"replace", SymReplace}, {"search", SymSearch},
	{"split", SymSplit},
}
