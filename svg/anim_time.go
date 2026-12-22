package svg

import (
	"math"
	"strconv"
	"strings"
)

// SMIL timing attribute parsers (SMIL 3.0 §5.4, SVG 1.1 §19.2.8).

// timeSpecKind classifies one begin/end list entry.
type timeSpecKind uint8

const (
	tsOffset     timeSpecKind = iota // "5s", "-1s"
	tsSyncbase                       // "id.begin+1s", "id.end"
	tsEvent                          // "click", "id.click+1s"
	tsRepeat                         // "id.repeat(2)+1s"
	tsAccessKey                      // "accessKey(a)"
	tsIndefinite                     // "indefinite"
	tsWallclock                      // "wallclock(...)" (never resolves)
)

// timeSpec is one parsed begin/end value.
type timeSpec struct {
	kind   timeSpecKind
	id     string  // referenced element id ("" = default event base)
	end    bool    // syncbase on the end of the referenced interval
	event  string  // event name (tsEvent) or key (tsAccessKey)
	repeat int     // iteration (tsRepeat)
	off    float64 // offset in seconds
}

// Parser limits.
const (
	maxTimeListEntries = 64
	maxTimeAttrLen     = 4096
)

// parseClock parses a SMIL Clock-value (full clock "hh:mm:ss.f", partial
// clock "mm:ss.f" or timecount "3.5s", "200ms", "2min", "1h", "4").
// Signs are not part of a clock value.
func parseClock(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 64 {
		return 0, false
	}
	if strings.IndexByte(s, ':') >= 0 {
		parts := strings.Split(s, ":")
		if len(parts) > 3 {
			return 0, false
		}
		var h, m float64
		var secStr string
		if len(parts) == 3 {
			hv, ok := digits(parts[0], 0)
			if !ok {
				return 0, false
			}
			h = hv
			mv, ok := digits(parts[1], 2)
			if !ok || mv > 59 {
				return 0, false
			}
			m = mv
			secStr = parts[2]
		} else {
			mv, ok := digits(parts[0], 2)
			if !ok || mv > 59 {
				return 0, false
			}
			m = mv
			secStr = parts[1]
		}
		ip, fp, _ := strings.Cut(secStr, ".")
		sv, ok := digits(ip, 2)
		if !ok || sv > 59 {
			return 0, false
		}
		if strings.Contains(secStr, ".") {
			if _, ok := digits(fp, 0); !ok {
				return 0, false
			}
			f, err := strconv.ParseFloat("0."+fp, 64)
			if err != nil {
				return 0, false
			}
			sv += f
		}
		v := h*3600 + m*60 + sv
		if !finite(v) {
			return 0, false
		}
		return v, true
	}
	// Timecount: digits ["." digits] [metric]
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	num, metric := s[:i], s[i:]
	if num == "" || num == "." || strings.Count(num, ".") > 1 || num[len(num)-1] == '.' {
		return 0, false
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || !finite(v) {
		return 0, false
	}
	switch metric {
	case "", "s":
	case "ms":
		v /= 1000
	case "min":
		v *= 60
	case "h":
		v *= 3600
	default:
		return 0, false
	}
	if !finite(v) {
		return 0, false
	}
	return v, true
}

// digits parses a run of ASCII digits; n > 0 requires exactly n digits
// (n == 0: one or more).
func digits(s string, n int) (float64, bool) {
	if s == "" || (n > 0 && len(s) != n) || len(s) > 20 {
		return 0, false
	}
	v := 0.0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + float64(s[i]-'0')
	}
	return v, true
}

// parseOffset parses an optional-signed clock value with optional
// whitespace around the sign ("+ 1s", "-0.5s", "2s").
func parseOffset(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	sign := 1.0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = strings.TrimSpace(s[1:])
	}
	v, ok := parseClock(s)
	if !ok {
		return 0, false
	}
	return sign * v, true
}

// parseTimeList parses a begin or end attribute value. ok is false when
// any entry is invalid (SMIL: the whole attribute is then in error).
func parseTimeList(s string) ([]timeSpec, bool) {
	if len(s) > maxTimeAttrLen {
		return nil, false
	}
	var out []timeSpec
	for _, part := range splitUnescaped(s, ';') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if len(out) >= maxTimeListEntries {
			break
		}
		ts, ok := parseTimeSpec(part)
		if !ok {
			return nil, false
		}
		out = append(out, ts)
	}
	return out, true
}

// splitUnescaped splits s at sep, honoring backslash escapes.
func splitUnescaped(s string, sep byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == sep {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// unescapeName removes backslash escapes from an id or event name.
func unescapeName(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func parseTimeSpec(s string) (timeSpec, bool) {
	switch {
	case s == "indefinite":
		return timeSpec{kind: tsIndefinite}, true
	case s[0] == '+' || s[0] == '-' || s[0] == '.' || (s[0] >= '0' && s[0] <= '9'):
		v, ok := parseOffset(s)
		return timeSpec{kind: tsOffset, off: v}, ok
	case strings.HasPrefix(s, "wallclock("):
		if !strings.HasSuffix(s, ")") {
			return timeSpec{}, false
		}
		return timeSpec{kind: tsWallclock}, true
	case strings.HasPrefix(s, "accessKey("):
		close := strings.IndexByte(s, ')')
		if close < 0 {
			return timeSpec{}, false
		}
		key := s[len("accessKey("):close]
		if key == "" {
			return timeSpec{}, false
		}
		ts := timeSpec{kind: tsAccessKey, event: key}
		if rest := strings.TrimSpace(s[close+1:]); rest != "" {
			v, ok := parseOffset(rest)
			if !ok || (rest[0] != '+' && rest[0] != '-') {
				return timeSpec{}, false
			}
			ts.off = v
		}
		return ts, true
	}
	// [Id "."] name [offset]: find the base token (up to an unescaped
	// sign or whitespace), then the optional offset.
	end := len(s)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			continue
		}
		if c == '+' || c == '-' || isWsp(c) {
			end = i
			break
		}
	}
	base, rest := s[:end], strings.TrimSpace(s[end:])
	if base == "" {
		return timeSpec{}, false
	}
	var off float64
	if rest != "" {
		if rest[0] != '+' && rest[0] != '-' {
			return timeSpec{}, false
		}
		v, ok := parseOffset(rest)
		if !ok {
			return timeSpec{}, false
		}
		off = v
	}
	// Split base at the last unescaped '.'.
	dot := -1
	for i := 0; i < len(base); i++ {
		if base[i] == '\\' {
			i++
			continue
		}
		if base[i] == '.' {
			dot = i
		}
	}
	id, name := "", base
	if dot >= 0 {
		id, name = unescapeName(base[:dot]), base[dot+1:]
		if id == "" || name == "" {
			return timeSpec{}, false
		}
	}
	if !validName(name) {
		return timeSpec{}, false
	}
	switch {
	case id != "" && (name == "begin" || name == "end"):
		return timeSpec{kind: tsSyncbase, id: id, end: name == "end", off: off}, true
	case id != "" && strings.HasPrefix(name, "repeat(") && strings.HasSuffix(name, ")"):
		n, err := strconv.Atoi(name[len("repeat(") : len(name)-1])
		if err != nil || n < 0 || n > 1<<20 {
			return timeSpec{}, false
		}
		return timeSpec{kind: tsRepeat, id: id, repeat: n, off: off}, true
	}
	return timeSpec{kind: tsEvent, id: id, event: canonicalEvent(unescapeName(name)), off: off}, true
}

func validName(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			continue
		}
		if !(isAlnum(c) || c == '_' || c == ':' || c == '-' || c == '(' || c == ')' || c >= 0x80) {
			return false
		}
	}
	return true
}

// canonicalEvent maps SVG 1.1 / SMIL event names to DOM event types.
func canonicalEvent(name string) string {
	switch name {
	case "activate", "DOMActivate":
		return "click"
	case "focusin", "DOMFocusIn":
		return "focusin"
	case "focusout", "DOMFocusOut":
		return "focusout"
	case "begin":
		return "beginEvent"
	case "end":
		return "endEvent"
	case "repeat":
		return "repeatEvent"
	}
	return name
}

// parseDur parses dur: a positive clock value, "indefinite" or "media"
// (both indefinite for animation elements). ok is false for errors.
func parseDur(s string) (v float64, ok bool) {
	s = strings.TrimSpace(s)
	switch s {
	case "indefinite", "media":
		return math.Inf(1), true
	}
	v, ok = parseClock(s)
	if !ok || v <= 0 {
		return 0, false
	}
	return v, true
}

// parseRepeatCount parses repeatCount: a positive number or "indefinite".
func parseRepeatCount(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "indefinite" {
		return math.Inf(1), true
	}
	v, ok := parseNumber(s)
	if !ok || !(v > 0) || !finite(v) {
		return 0, false
	}
	return v, true
}

// parseRepeatDur parses repeatDur: a clock value or "indefinite".
func parseRepeatDur(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "indefinite" {
		return math.Inf(1), true
	}
	v, ok := parseClock(s)
	if !ok || v <= 0 {
		return 0, false
	}
	return v, true
}

// parseMinMax parses min/max: a clock value, "media" or (max only)
// "indefinite".
func parseMinMax(s string, isMax bool) (float64, bool) {
	s = strings.TrimSpace(s)
	switch s {
	case "media":
		if isMax {
			return math.Inf(1), true
		}
		return 0, true
	case "indefinite":
		if isMax {
			return math.Inf(1), true
		}
		return 0, false
	}
	v, ok := parseClock(s)
	if !ok || v < 0 {
		return 0, false
	}
	return v, true
}

// parseKeyTimes parses a semicolon-separated list of numbers in [0,1].
func parseKeyTimes(s string) ([]float64, bool) {
	return parseSemicolonNumbers(s, 1)
}

func parseSemicolonNumbers(s string, perEntry int) ([]float64, bool) {
	if len(s) > 1<<16 {
		return nil, false
	}
	var out []float64
	parts := strings.Split(s, ";")
	// A trailing semicolon is tolerated (browsers accept "0;1;").
	if len(parts) > 1 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	for _, p := range parts {
		nums, ok := parseNumberList(p)
		if !ok || len(nums) != perEntry {
			return nil, false
		}
		for _, v := range nums {
			if !finite(v) || v < 0 || v > 1 {
				return nil, false
			}
		}
		out = append(out, nums...)
	}
	return out, len(out) > 0
}

// parseKeySplines parses keySplines: groups of four numbers in [0,1].
func parseKeySplines(s string) ([][4]float64, bool) {
	nums, ok := parseSemicolonNumbers(s, 4)
	if !ok {
		return nil, false
	}
	out := make([][4]float64, len(nums)/4)
	for i := range out {
		copy(out[i][:], nums[i*4:i*4+4])
	}
	return out, true
}

// splitValues splits a values attribute at semicolons (empty trailing
// entries are dropped).
func splitValues(s string) []string {
	parts := strings.Split(s, ";")
	if len(parts) > 1 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	if len(parts) > maxAnimValues {
		parts = parts[:maxAnimValues]
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

const maxAnimValues = 1024
