package regexp

import (
	"strings"
	"sync"
	"unicode"
)

// Unicode property escapes (\p{...}) for General_Category, Script,
// Script_Extensions and the binary properties listed in the spec's
// table-binary-unicode-properties.

var gcAliases = map[string]string{
	"C": "C", "Other": "C",
	"Cc": "Cc", "Control": "Cc", "cntrl": "Cc",
	"Cf": "Cf", "Format": "Cf",
	"Cn": "Cn", "Unassigned": "Cn",
	"Co": "Co", "Private_Use": "Co",
	"Cs": "Cs", "Surrogate": "Cs",
	"L": "L", "Letter": "L",
	"LC": "LC", "Cased_Letter": "LC",
	"Ll": "Ll", "Lowercase_Letter": "Ll",
	"Lm": "Lm", "Modifier_Letter": "Lm",
	"Lo": "Lo", "Other_Letter": "Lo",
	"Lt": "Lt", "Titlecase_Letter": "Lt",
	"Lu": "Lu", "Uppercase_Letter": "Lu",
	"M": "M", "Mark": "M", "Combining_Mark": "M",
	"Mc": "Mc", "Spacing_Mark": "Mc",
	"Me": "Me", "Enclosing_Mark": "Me",
	"Mn": "Mn", "Nonspacing_Mark": "Mn",
	"N": "N", "Number": "N",
	"Nd": "Nd", "Decimal_Number": "Nd", "digit": "Nd",
	"Nl": "Nl", "Letter_Number": "Nl",
	"No": "No", "Other_Number": "No",
	"P": "P", "Punctuation": "P", "punct": "P",
	"Pc": "Pc", "Connector_Punctuation": "Pc",
	"Pd": "Pd", "Dash_Punctuation": "Pd",
	"Pe": "Pe", "Close_Punctuation": "Pe",
	"Pf": "Pf", "Final_Punctuation": "Pf",
	"Pi": "Pi", "Initial_Punctuation": "Pi",
	"Po": "Po", "Other_Punctuation": "Po",
	"Ps": "Ps", "Open_Punctuation": "Ps",
	"S": "S", "Symbol": "S",
	"Sc": "Sc", "Currency_Symbol": "Sc",
	"Sk": "Sk", "Modifier_Symbol": "Sk",
	"Sm": "Sm", "Math_Symbol": "Sm",
	"So": "So", "Other_Symbol": "So",
	"Z": "Z", "Separator": "Z",
	"Zl": "Zl", "Line_Separator": "Zl",
	"Zp": "Zp", "Paragraph_Separator": "Zp",
	"Zs": "Zs", "Space_Separator": "Zs",
}

var binaryAliases = map[string]string{
	"ASCII": "ASCII", "ASCII_Hex_Digit": "ASCII_Hex_Digit", "AHex": "ASCII_Hex_Digit",
	"Alphabetic": "Alphabetic", "Alpha": "Alphabetic", "Any": "Any", "Assigned": "Assigned",
	"Bidi_Control": "Bidi_Control", "Bidi_C": "Bidi_Control",
	"Bidi_Mirrored": "Bidi_Mirrored", "Bidi_M": "Bidi_Mirrored",
	"Case_Ignorable": "Case_Ignorable", "CI": "Case_Ignorable", "Cased": "Cased",
	"Changes_When_Casefolded": "Changes_When_Casefolded", "CWCF": "Changes_When_Casefolded",
	"Changes_When_Casemapped": "Changes_When_Casemapped", "CWCM": "Changes_When_Casemapped",
	"Changes_When_Lowercased": "Changes_When_Lowercased", "CWL": "Changes_When_Lowercased",
	"Changes_When_NFKC_Casefolded": "Changes_When_NFKC_Casefolded", "CWKCF": "Changes_When_NFKC_Casefolded",
	"Changes_When_Titlecased": "Changes_When_Titlecased", "CWT": "Changes_When_Titlecased",
	"Changes_When_Uppercased": "Changes_When_Uppercased", "CWU": "Changes_When_Uppercased",
	"Dash": "Dash", "Default_Ignorable_Code_Point": "Default_Ignorable_Code_Point", "DI": "Default_Ignorable_Code_Point",
	"Deprecated": "Deprecated", "Dep": "Deprecated", "Diacritic": "Diacritic", "Dia": "Diacritic",
	"Emoji": "Emoji", "Emoji_Component": "Emoji_Component", "EComp": "Emoji_Component",
	"Emoji_Modifier": "Emoji_Modifier", "EMod": "Emoji_Modifier",
	"Emoji_Modifier_Base": "Emoji_Modifier_Base", "EBase": "Emoji_Modifier_Base",
	"Emoji_Presentation": "Emoji_Presentation", "EPres": "Emoji_Presentation",
	"Extended_Pictographic": "Extended_Pictographic", "ExtPict": "Extended_Pictographic",
	"Extender": "Extender", "Ext": "Extender",
	"Grapheme_Base": "Grapheme_Base", "Gr_Base": "Grapheme_Base",
	"Grapheme_Extend": "Grapheme_Extend", "Gr_Ext": "Grapheme_Extend",
	"Hex_Digit": "Hex_Digit", "Hex": "Hex_Digit",
	"IDS_Binary_Operator": "IDS_Binary_Operator", "IDSB": "IDS_Binary_Operator",
	"IDS_Trinary_Operator": "IDS_Trinary_Operator", "IDST": "IDS_Trinary_Operator",
	"ID_Continue": "ID_Continue", "IDC": "ID_Continue", "ID_Start": "ID_Start", "IDS": "ID_Start",
	"Ideographic": "Ideographic", "Ideo": "Ideographic",
	"Join_Control": "Join_Control", "Join_C": "Join_Control",
	"Logical_Order_Exception": "Logical_Order_Exception", "LOE": "Logical_Order_Exception",
	"Lowercase": "Lowercase", "Lower": "Lowercase", "Math": "Math",
	"Noncharacter_Code_Point": "Noncharacter_Code_Point", "NChar": "Noncharacter_Code_Point",
	"Pattern_Syntax": "Pattern_Syntax", "Pat_Syn": "Pattern_Syntax",
	"Pattern_White_Space": "Pattern_White_Space", "Pat_WS": "Pattern_White_Space",
	"Quotation_Mark": "Quotation_Mark", "QMark": "Quotation_Mark", "Radical": "Radical",
	"Regional_Indicator": "Regional_Indicator", "RI": "Regional_Indicator",
	"Sentence_Terminal": "Sentence_Terminal", "STerm": "Sentence_Terminal",
	"Soft_Dotted": "Soft_Dotted", "SD": "Soft_Dotted",
	"Terminal_Punctuation": "Terminal_Punctuation", "Term": "Terminal_Punctuation",
	"Unified_Ideograph": "Unified_Ideograph", "UIdeo": "Unified_Ideograph",
	"Uppercase": "Uppercase", "Upper": "Uppercase",
	"Variation_Selector": "Variation_Selector", "VS": "Variation_Selector",
	"White_Space": "White_Space", "space": "White_Space",
	"XID_Continue": "XID_Continue", "XIDC": "XID_Continue", "XID_Start": "XID_Start", "XIDS": "XID_Start",
}

// Script codes for scripts newer than the generated alias table.
var extraScriptAliases = map[string]string{
	"Gara": "Garay", "Gukh": "Gurung_Khema", "Krai": "Kirat_Rai", "Onao": "Ol_Onal",
	"Sunu": "Sunuwar", "Todr": "Todhri", "Tutg": "Tulu_Tigalari",
	"Berf": "Beria_Erfe", "Chis": "Chisoi", "Sidt": "Sidetic", "Tayo": "Tai_Yo", "Tols": "Tolong_Siki",
}

var propCache sync.Map // string -> charSet

func cached(key string, f func() charSet) charSet {
	if v, ok := propCache.Load(key); ok {
		return v.(charSet)
	}
	s := f()
	propCache.Store(key, s)
	return s
}

func tbl(t *unicode.RangeTable) charSet { return fromTable(t) }

func unionAll(sets ...charSet) charSet {
	var r []rng
	for _, s := range sets {
		r = append(r, s...)
	}
	return normalize(r)
}

var goCategories = []string{"Lu", "Ll", "Lt", "Lm", "Lo", "Mn", "Mc", "Me", "Nd", "Nl", "No",
	"Pc", "Pd", "Ps", "Pe", "Pi", "Pf", "Po", "Sm", "Sc", "Sk", "So", "Zs", "Zl", "Zp", "Cc", "Cf", "Cs", "Co"}

func gcSet(v string) charSet {
	return cached("gc="+v, func() charSet {
		switch v {
		case "Cn":
			var all []charSet
			for _, c := range goCategories {
				all = append(all, gcSet(c))
			}
			return complement(unionAll(all...), maxCodePoint)
		case "C":
			return unionAll(gcSet("Cc"), gcSet("Cf"), gcSet("Cs"), gcSet("Co"), gcSet("Cn"))
		case "LC":
			return unionAll(gcSet("Lu"), gcSet("Ll"), gcSet("Lt"))
		case "L", "M", "N", "P", "S", "Z":
			var all []charSet
			for _, c := range goCategories {
				if c[:1] == v {
					all = append(all, gcSet(c))
				}
			}
			return unionAll(all...)
		}
		t := unicode.Categories[v]
		if t == nil {
			return nil
		}
		return tbl(t)
	})
}

func scriptLong(v string) (string, bool) {
	if _, ok := unicode.Scripts[v]; ok {
		return v, true
	}
	if v == "Unknown" || v == "Katakana_Or_Hiragana" {
		return v, true
	}
	if l, ok := scriptAliases[v]; ok {
		if _, ok := unicode.Scripts[l]; ok || l == "Unknown" || l == "Katakana_Or_Hiragana" {
			return l, true
		}
		return "", false
	}
	if l, ok := extraScriptAliases[v]; ok {
		if _, ok := unicode.Scripts[l]; ok {
			return l, true
		}
	}
	// Long names known only to the alias table (value side).
	for _, l := range scriptAliases {
		if l == v {
			if _, ok := unicode.Scripts[l]; ok {
				return l, true
			}
		}
	}
	return "", false
}

func scriptSet(long string) charSet {
	return cached("sc="+long, func() charSet {
		switch long {
		case "Katakana_Or_Hiragana":
			return nil
		case "Unknown":
			var all []rng
			for _, t := range unicode.Scripts {
				all = append(all, fromTable(t)...)
			}
			return complement(normalize(all), maxCodePoint)
		}
		return tbl(unicode.Scripts[long])
	})
}

var scxDeltaAll = sync.OnceValue(func() charSet {
	var r []rng
	for _, d := range scxDelta {
		r = append(r, rng{d.lo, d.hi})
	}
	return normalize(r)
})

func scriptExtSet(long string) charSet {
	return cached("scx="+long, func() charSet {
		base := subtract(scriptSet(long), scxDeltaAll())
		var add []rng
		for _, d := range scxDelta {
			for _, s := range strings.Fields(d.scripts) {
				if s == long {
					add = append(add, rng{d.lo, d.hi})
					break
				}
			}
		}
		return union(base, normalize(add))
	})
}

func binarySet(name string) charSet {
	return cached("bin="+name, func() charSet {
		P := func(t *unicode.RangeTable) charSet { return tbl(t) }
		switch name {
		case "ASCII":
			return rangeSet(0, 0x7F)
		case "Any":
			return rangeSet(0, maxCodePoint)
		case "Assigned":
			return complement(gcSet("Cn"), maxCodePoint)
		case "ASCII_Hex_Digit":
			return P(unicode.ASCII_Hex_Digit)
		case "Alphabetic":
			return unionAll(binarySet("Uppercase"), binarySet("Lowercase"), gcSet("Lt"), gcSet("Lm"), gcSet("Lo"), gcSet("Nl"), P(unicode.Other_Alphabetic))
		case "Bidi_Control":
			return P(unicode.Bidi_Control)
		case "Cased":
			return unionAll(binarySet("Uppercase"), binarySet("Lowercase"), gcSet("Lt"))
		case "Dash":
			return P(unicode.Dash)
		case "Deprecated":
			return P(unicode.Deprecated)
		case "Diacritic":
			return P(unicode.Diacritic)
		case "Extender":
			return P(unicode.Extender)
		case "Grapheme_Extend":
			return unionAll(gcSet("Me"), gcSet("Mn"), P(unicode.Other_Grapheme_Extend))
		case "Grapheme_Base":
			ex := unionAll(gcSet("Cc"), gcSet("Cf"), gcSet("Cs"), gcSet("Co"), gcSet("Cn"), gcSet("Zl"), gcSet("Zp"), binarySet("Grapheme_Extend"))
			return complement(ex, maxCodePoint)
		case "Hex_Digit":
			return P(unicode.Hex_Digit)
		case "IDS_Binary_Operator":
			return P(unicode.IDS_Binary_Operator)
		case "IDS_Trinary_Operator":
			return P(unicode.IDS_Trinary_Operator)
		case "ID_Start":
			s := unionAll(gcSet("L"), gcSet("Nl"), P(unicode.Other_ID_Start))
			return subtract(s, unionAll(P(unicode.Pattern_Syntax), P(unicode.Pattern_White_Space)))
		case "ID_Continue":
			s := unionAll(binarySet("ID_Start"), gcSet("Mn"), gcSet("Mc"), gcSet("Nd"), gcSet("Pc"), P(unicode.Other_ID_Continue))
			return subtract(s, unionAll(P(unicode.Pattern_Syntax), P(unicode.Pattern_White_Space)))
		case "XID_Start":
			return subtract(binarySet("ID_Start"), fromPairs(xidStartRemove))
		case "XID_Continue":
			return subtract(binarySet("ID_Continue"), fromPairs(xidContinueRemove))
		case "Ideographic":
			return P(unicode.Ideographic)
		case "Join_Control":
			return P(unicode.Join_Control)
		case "Logical_Order_Exception":
			return P(unicode.Logical_Order_Exception)
		case "Lowercase":
			return unionAll(gcSet("Ll"), P(unicode.Other_Lowercase))
		case "Uppercase":
			return unionAll(gcSet("Lu"), P(unicode.Other_Uppercase))
		case "Math":
			return unionAll(gcSet("Sm"), P(unicode.Other_Math))
		case "Noncharacter_Code_Point":
			return P(unicode.Noncharacter_Code_Point)
		case "Pattern_Syntax":
			return P(unicode.Pattern_Syntax)
		case "Pattern_White_Space":
			return P(unicode.Pattern_White_Space)
		case "Quotation_Mark":
			return P(unicode.Quotation_Mark)
		case "Radical":
			return P(unicode.Radical)
		case "Regional_Indicator":
			return P(unicode.Regional_Indicator)
		case "Sentence_Terminal":
			return P(unicode.Sentence_Terminal)
		case "Soft_Dotted":
			return P(unicode.Soft_Dotted)
		case "Terminal_Punctuation":
			return P(unicode.Terminal_Punctuation)
		case "Unified_Ideograph":
			return P(unicode.Unified_Ideograph)
		case "Variation_Selector":
			return P(unicode.Variation_Selector)
		case "White_Space":
			return P(unicode.White_Space)
		}
		if p, ok := ucdBinaryProps[name]; ok {
			return fromPairs(p)
		}
		return nil
	})
}

// lookupProperty resolves the contents of \p{...}. It returns the set, or
// ok=false if the name is invalid. For v-mode, string properties are
// returned in strs (and isStrings=true).
func lookupProperty(body string, vmode bool) (set charSet, strs [][]rune, isStrings bool, ok bool) {
	if i := strings.IndexByte(body, '='); i >= 0 {
		name, val := body[:i], body[i+1:]
		switch name {
		case "General_Category", "gc":
			if g, ok := gcAliases[val]; ok {
				return gcSet(g), nil, false, true
			}
		case "Script", "sc":
			if l, ok := scriptLong(val); ok {
				return scriptSet(l), nil, false, true
			}
		case "Script_Extensions", "scx":
			if l, ok := scriptLong(val); ok {
				return scriptExtSet(l), nil, false, true
			}
		}
		return nil, nil, false, false
	}
	if g, ok := gcAliases[body]; ok {
		return gcSet(g), nil, false, true
	}
	if b, ok := binaryAliases[body]; ok {
		return binarySet(b), nil, false, true
	}
	if vmode {
		if s, ok := stringProperty(body); ok {
			return nil, s, true, true
		}
	}
	return nil, nil, false, false
}
