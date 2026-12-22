package windows

// Portable (non-syscall) keyboard tables, testable on any OS.

// scanCodes maps a Windows scancode (set 1; 0xE0xx for extended keys) to
// a DOM KeyboardEvent.code value (UI Events KeyboardEvent code Values,
// "Windows" column).
var scanCodes = map[uint16]string{
	0x0001: "Escape",
	0x0002: "Digit1", 0x0003: "Digit2", 0x0004: "Digit3", 0x0005: "Digit4", 0x0006: "Digit5",
	0x0007: "Digit6", 0x0008: "Digit7", 0x0009: "Digit8", 0x000A: "Digit9", 0x000B: "Digit0",
	0x000C: "Minus", 0x000D: "Equal", 0x000E: "Backspace", 0x000F: "Tab",
	0x0010: "KeyQ", 0x0011: "KeyW", 0x0012: "KeyE", 0x0013: "KeyR", 0x0014: "KeyT",
	0x0015: "KeyY", 0x0016: "KeyU", 0x0017: "KeyI", 0x0018: "KeyO", 0x0019: "KeyP",
	0x001A: "BracketLeft", 0x001B: "BracketRight", 0x001C: "Enter", 0x001D: "ControlLeft",
	0x001E: "KeyA", 0x001F: "KeyS", 0x0020: "KeyD", 0x0021: "KeyF", 0x0022: "KeyG",
	0x0023: "KeyH", 0x0024: "KeyJ", 0x0025: "KeyK", 0x0026: "KeyL",
	0x0027: "Semicolon", 0x0028: "Quote", 0x0029: "Backquote", 0x002A: "ShiftLeft",
	0x002B: "Backslash",
	0x002C: "KeyZ", 0x002D: "KeyX", 0x002E: "KeyC", 0x002F: "KeyV", 0x0030: "KeyB",
	0x0031: "KeyN", 0x0032: "KeyM",
	0x0033: "Comma", 0x0034: "Period", 0x0035: "Slash", 0x0036: "ShiftRight",
	0x0037: "NumpadMultiply", 0x0038: "AltLeft", 0x0039: "Space", 0x003A: "CapsLock",
	0x003B: "F1", 0x003C: "F2", 0x003D: "F3", 0x003E: "F4", 0x003F: "F5",
	0x0040: "F6", 0x0041: "F7", 0x0042: "F8", 0x0043: "F9", 0x0044: "F10",
	0x0045: "Pause", 0x0046: "ScrollLock",
	0x0047: "Numpad7", 0x0048: "Numpad8", 0x0049: "Numpad9", 0x004A: "NumpadSubtract",
	0x004B: "Numpad4", 0x004C: "Numpad5", 0x004D: "Numpad6", 0x004E: "NumpadAdd",
	0x004F: "Numpad1", 0x0050: "Numpad2", 0x0051: "Numpad3", 0x0052: "Numpad0",
	0x0053: "NumpadDecimal", 0x0054: "PrintScreen", 0x0056: "IntlBackslash",
	0x0057: "F11", 0x0058: "F12", 0x0059: "NumpadEqual",
	0x0064: "F13", 0x0065: "F14", 0x0066: "F15", 0x0067: "F16", 0x0068: "F17",
	0x0069: "F18", 0x006A: "F19", 0x006B: "F20", 0x006C: "F21", 0x006D: "F22",
	0x006E: "F23", 0x0076: "F24",
	0x0070: "KanaMode", 0x0071: "Lang2", 0x0072: "Lang1", 0x0073: "IntlRo",
	0x0079: "Convert", 0x007B: "NonConvert", 0x007D: "IntlYen", 0x007E: "NumpadComma",

	0xE010: "MediaTrackPrevious", 0xE019: "MediaTrackNext", 0xE01C: "NumpadEnter",
	0xE01D: "ControlRight", 0xE020: "AudioVolumeMute", 0xE021: "LaunchApp2",
	0xE022: "MediaPlayPause", 0xE024: "MediaStop", 0xE02E: "AudioVolumeDown",
	0xE030: "AudioVolumeUp", 0xE032: "BrowserHome", 0xE035: "NumpadDivide",
	0xE037: "PrintScreen", 0xE038: "AltRight", 0xE045: "NumLock", 0xE046: "Pause",
	0xE047: "Home", 0xE048: "ArrowUp", 0xE049: "PageUp", 0xE04B: "ArrowLeft",
	0xE04D: "ArrowRight", 0xE04F: "End", 0xE050: "ArrowDown", 0xE051: "PageDown",
	0xE052: "Insert", 0xE053: "Delete", 0xE05B: "MetaLeft", 0xE05C: "MetaRight",
	0xE05D: "ContextMenu", 0xE05E: "Power", 0xE05F: "Sleep", 0xE063: "WakeUp",
	0xE065: "BrowserSearch", 0xE066: "BrowserFavorites", 0xE067: "BrowserRefresh",
	0xE068: "BrowserStop", 0xE069: "BrowserForward", 0xE06A: "BrowserBack",
	0xE06B: "LaunchApp1", 0xE06C: "LaunchMail", 0xE06D: "MediaSelect",
}

// scanToCode returns the DOM code for a scancode (with 0xE000 set for
// extended keys), or "".
func scanToCode(sc uint16) string { return scanCodes[sc] }

// vkNames maps virtual-key codes of non-printable keys to DOM key values.
// Keys that produce characters (letters, digits, punctuation, space,
// numpad digits) are absent: their key value comes from WM_CHAR.
var vkNames = map[uint32]string{
	0x03: "Cancel", 0x08: "Backspace", 0x09: "Tab", 0x0C: "Clear", 0x0D: "Enter",
	0x10: "Shift", 0x11: "Control", 0x12: "Alt", 0x13: "Pause", 0x14: "CapsLock",
	0x15: "KanaMode", 0x17: "JunjaMode", 0x18: "FinalMode", 0x19: "KanjiMode",
	0x1B: "Escape", 0x1C: "Convert", 0x1D: "NonConvert", 0x1E: "Accept", 0x1F: "ModeChange",
	0x21: "PageUp", 0x22: "PageDown", 0x23: "End", 0x24: "Home",
	0x25: "ArrowLeft", 0x26: "ArrowUp", 0x27: "ArrowRight", 0x28: "ArrowDown",
	0x29: "Select", 0x2A: "Print", 0x2B: "Execute", 0x2C: "PrintScreen",
	0x2D: "Insert", 0x2E: "Delete", 0x2F: "Help",
	0x5B: "Meta", 0x5C: "Meta", 0x5D: "ContextMenu", 0x5F: "Standby",
	0x70: "F1", 0x71: "F2", 0x72: "F3", 0x73: "F4", 0x74: "F5", 0x75: "F6",
	0x76: "F7", 0x77: "F8", 0x78: "F9", 0x79: "F10", 0x7A: "F11", 0x7B: "F12",
	0x7C: "F13", 0x7D: "F14", 0x7E: "F15", 0x7F: "F16", 0x80: "F17", 0x81: "F18",
	0x82: "F19", 0x83: "F20", 0x84: "F21", 0x85: "F22", 0x86: "F23", 0x87: "F24",
	0x90: "NumLock", 0x91: "ScrollLock",
	0xA0: "Shift", 0xA1: "Shift", 0xA2: "Control", 0xA3: "Control", 0xA4: "Alt", 0xA5: "Alt",
	0xA6: "BrowserBack", 0xA7: "BrowserForward", 0xA8: "BrowserRefresh", 0xA9: "BrowserStop",
	0xAA: "BrowserSearch", 0xAB: "BrowserFavorites", 0xAC: "BrowserHome",
	0xAD: "AudioVolumeMute", 0xAE: "AudioVolumeDown", 0xAF: "AudioVolumeUp",
	0xB0: "MediaTrackNext", 0xB1: "MediaTrackPrevious", 0xB2: "MediaStop", 0xB3: "MediaPlayPause",
	0xB4: "LaunchMail", 0xB5: "LaunchMediaPlayer", 0xB6: "LaunchApplication1", 0xB7: "LaunchApplication2",
	0xE5: "Process", 0xF6: "Attn", 0xF7: "CrSel", 0xF8: "ExSel", 0xF9: "EraseEof",
	0xFA: "Play", 0xFB: "ZoomToggle",
}

// vkToKey returns the DOM key value for a non-printable virtual key, or
// "" if the key's value comes from the character it produces.
func vkToKey(vk uint32) string { return vkNames[vk] }

// isPrintable reports whether s is non-empty text without control
// characters (C0, DEL, C1).
func isPrintable(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return false
		}
	}
	return true
}

// utf16Decoder pairs UTF-16 surrogates delivered one code unit at a time
// (WM_CHAR, VK_PACKET input).
type utf16Decoder struct{ hi uint16 }

// feed returns the decoded rune when u completes a code point. A lone
// surrogate yields U+FFFD.
func (d *utf16Decoder) feed(u uint16) (rune, bool) {
	switch {
	case u >= 0xD800 && u < 0xDC00:
		bad := d.hi != 0
		d.hi = u
		if bad {
			return 0xFFFD, true
		}
		return 0, false
	case u >= 0xDC00 && u < 0xE000:
		if d.hi == 0 {
			return 0xFFFD, true
		}
		r := (rune(d.hi)-0xD800)<<10 | (rune(u) - 0xDC00) + 0x10000
		d.hi = 0
		return r, true
	default:
		d.hi = 0
		return rune(u), true
	}
}

// pending reports whether a high surrogate is waiting for its pair.
func (d *utf16Decoder) pending() bool { return d.hi != 0 }

// utf16CursorToByte converts a cursor position in UTF-16 code units in
// the UTF-16 string u into a byte offset in its UTF-8 encoding.
func utf16CursorToByte(u []uint16, cur int) int {
	if cur <= 0 {
		return 0
	}
	n := 0
	var d utf16Decoder
	for i := 0; i < len(u) && i < cur; i++ {
		if r, ok := d.feed(u[i]); ok {
			n += runeLen(r)
		}
	}
	return n
}

func runeLen(r rune) int {
	switch {
	case r < 0x80:
		return 1
	case r < 0x800:
		return 2
	case r < 0x10000:
		return 3
	}
	return 4
}

// decodeUTF16 decodes u (stopping at a NUL) with U+FFFD for unpaired
// surrogates.
func decodeUTF16(u []uint16) string {
	out := make([]rune, 0, len(u))
	var d utf16Decoder
	for _, c := range u {
		if c == 0 {
			break
		}
		if r, ok := d.feed(c); ok {
			out = append(out, r)
		}
	}
	if d.pending() {
		out = append(out, 0xFFFD)
	}
	return string(out)
}

// crlfToLF and lfToCRLF convert clipboard line endings.
func crlfToLF(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			continue
		}
		b = append(b, s[i])
	}
	return string(b)
}

func lfToCRLF(s string) string {
	b := make([]byte, 0, len(s)+len(s)/16)
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' && (i == 0 || s[i-1] != '\r') {
			b = append(b, '\r')
		}
		b = append(b, s[i])
	}
	return string(b)
}
