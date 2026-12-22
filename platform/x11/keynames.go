package x11

import "strconv"

// namedKeys maps non-printing keysyms to DOM KeyboardEvent.key values.
var namedKeys = map[uint32]string{
	0xff08: "Backspace",
	0xff09: "Tab",
	0xfe20: "Tab", // ISO_Left_Tab (Shift+Tab)
	0xff0a: "Enter",
	0xff0b: "Clear",
	0xff0d: "Enter",
	0xff13: "Pause",
	0xff14: "ScrollLock",
	0xff15: "PrintScreen", // Sys_Req
	0xff1b: "Escape",
	0xffff: "Delete",
	0xff20: "Compose", // Multi_key
	0xff21: "KanjiMode",
	0xff22: "NonConvert", // Muhenkan
	0xff23: "Convert",    // Henkan
	0xff24: "Romaji",
	0xff25: "Hiragana",
	0xff26: "Katakana",
	0xff27: "HiraganaKatakana",
	0xff28: "Zenkaku",
	0xff29: "Hankaku",
	0xff2a: "ZenkakuHankaku",
	0xff2d: "KanaMode",
	0xff31: "HangulMode",
	0xff34: "HanjaMode",
	0xff37: "Eisu",
	0xff50: "Home",
	0xff51: "ArrowLeft",
	0xff52: "ArrowUp",
	0xff53: "ArrowRight",
	0xff54: "ArrowDown",
	0xff55: "PageUp",
	0xff56: "PageDown",
	0xff57: "End",
	0xff58: "Home", // Begin
	0xff60: "Select",
	0xff61: "PrintScreen",
	0xff62: "Execute",
	0xff63: "Insert",
	0xff65: "Undo",
	0xff66: "Redo",
	0xff67: "ContextMenu",
	0xff68: "Find",
	0xff69: "Cancel",
	0xff6a: "Help",
	0xff6b: "Pause", // Break
	0xff7e: "ModeChange",
	0xff7f: "NumLock",
	0xff89: "Tab",   // KP_Tab
	0xff8d: "Enter", // KP_Enter
	0xff91: "F1",
	0xff92: "F2",
	0xff93: "F3",
	0xff94: "F4",
	0xff95: "Home",
	0xff96: "ArrowLeft",
	0xff97: "ArrowUp",
	0xff98: "ArrowRight",
	0xff99: "ArrowDown",
	0xff9a: "PageUp",
	0xff9b: "PageDown",
	0xff9c: "End",
	0xff9d: "Clear", // KP_Begin
	0xff9e: "Insert",
	0xff9f: "Delete",
	0xffe1: "Shift",
	0xffe2: "Shift",
	0xffe3: "Control",
	0xffe4: "Control",
	0xffe5: "CapsLock",
	0xffe6: "CapsLock",
	0xffe7: "Meta",
	0xffe8: "Meta",
	0xffe9: "Alt",
	0xffea: "Alt",
	0xffeb: "Meta",
	0xffec: "Meta",
	0xffed: "Hyper",
	0xffee: "Hyper",
	0xfe03: "AltGraph",
	0xfe11: "AltGraph", // ISO_Level5_Shift (closest DOM value)
	0xfe08: "GroupNext",
	0xfe0a: "GroupPrevious",
	0xfe0c: "GroupFirst",
	0xfe0e: "GroupLast",
	// XF86 multimedia keys.
	0x1008ff02: "BrightnessUp",
	0x1008ff03: "BrightnessDown",
	0x1008ff10: "Standby",
	0x1008ff11: "AudioVolumeDown",
	0x1008ff12: "AudioVolumeMute",
	0x1008ff13: "AudioVolumeUp",
	0x1008ff14: "MediaPlayPause",
	0x1008ff15: "MediaStop",
	0x1008ff16: "MediaTrackPrevious",
	0x1008ff17: "MediaTrackNext",
	0x1008ff18: "BrowserHome",
	0x1008ff19: "LaunchMail",
	0x1008ff1b: "BrowserSearch",
	0x1008ff1c: "MediaRecord",
	0x1008ff1d: "LaunchApplication2", // Calculator
	0x1008ff26: "BrowserBack",
	0x1008ff27: "BrowserForward",
	0x1008ff28: "BrowserStop",
	0x1008ff29: "BrowserRefresh",
	0x1008ff2a: "Power",
	0x1008ff2c: "Eject",
	0x1008ff2f: "Standby", // Sleep
	0x1008ff30: "BrowserFavorites",
	0x1008ff31: "MediaPause",
	0x1008ff33: "LaunchApplication1", // MyComputer
	0x1008ff3e: "MediaRewind",
	0x1008ff56: "Close",
	0x1008ff57: "Copy",
	0x1008ff58: "Cut",
	0x1008ff68: "New",
	0x1008ff6b: "Open",
	0x1008ff6d: "Paste",
	0x1008ff73: "Redo",
	0x1008ff77: "Save",
	0x1008ff7d: "Print",
	0x1008ff87: "MediaFastForward",
	0x1008ff97: "MediaFastForward",
	0x1008ffb2: "MicrophoneToggle",
}

// KeysymKey returns the DOM key value for a keysym and whether it is a
// printable character (in which case key is that character).
func KeysymKey(ks uint32) (key string, printable bool) {
	if name, ok := namedKeys[ks]; ok {
		return name, false
	}
	if ks >= 0xffbe && ks <= 0xffe0 { // F1..F35
		return "F" + strconv.Itoa(int(ks-0xffbe+1)), false
	}
	if ks >= 0xfe50 && ks <= 0xfe93 { // dead keys
		return "Dead", false
	}
	if r := KeysymToRune(ks); r >= 0x20 && r != 0x7f && !(r >= 0x80 && r < 0xa0) {
		return string(r), true
	}
	return "Unidentified", false
}

// evdevCodes maps Linux evdev key codes (X keycode - 8 under the evdev
// and Xvfb/XKB "base" keycodes) to DOM KeyboardEvent.code values.
var evdevCodes = map[int]string{
	1: "Escape", 2: "Digit1", 3: "Digit2", 4: "Digit3", 5: "Digit4", 6: "Digit5",
	7: "Digit6", 8: "Digit7", 9: "Digit8", 10: "Digit9", 11: "Digit0",
	12: "Minus", 13: "Equal", 14: "Backspace", 15: "Tab",
	16: "KeyQ", 17: "KeyW", 18: "KeyE", 19: "KeyR", 20: "KeyT", 21: "KeyY", 22: "KeyU",
	23: "KeyI", 24: "KeyO", 25: "KeyP", 26: "BracketLeft", 27: "BracketRight",
	28: "Enter", 29: "ControlLeft",
	30: "KeyA", 31: "KeyS", 32: "KeyD", 33: "KeyF", 34: "KeyG", 35: "KeyH", 36: "KeyJ",
	37: "KeyK", 38: "KeyL", 39: "Semicolon", 40: "Quote", 41: "Backquote",
	42: "ShiftLeft", 43: "Backslash",
	44: "KeyZ", 45: "KeyX", 46: "KeyC", 47: "KeyV", 48: "KeyB", 49: "KeyN", 50: "KeyM",
	51: "Comma", 52: "Period", 53: "Slash", 54: "ShiftRight", 55: "NumpadMultiply",
	56: "AltLeft", 57: "Space", 58: "CapsLock",
	59: "F1", 60: "F2", 61: "F3", 62: "F4", 63: "F5", 64: "F6", 65: "F7", 66: "F8",
	67: "F9", 68: "F10", 69: "NumLock", 70: "ScrollLock",
	71: "Numpad7", 72: "Numpad8", 73: "Numpad9", 74: "NumpadSubtract",
	75: "Numpad4", 76: "Numpad5", 77: "Numpad6", 78: "NumpadAdd",
	79: "Numpad1", 80: "Numpad2", 81: "Numpad3", 82: "Numpad0", 83: "NumpadDecimal",
	85: "Lang5", 86: "IntlBackslash", 87: "F11", 88: "F12", 89: "IntlRo",
	90: "Lang3", 91: "Lang4", 92: "Convert", 93: "KanaMode", 94: "NonConvert",
	96: "NumpadEnter", 97: "ControlRight", 98: "NumpadDivide", 99: "PrintScreen",
	100: "AltRight", 102: "Home", 103: "ArrowUp", 104: "PageUp",
	105: "ArrowLeft", 106: "ArrowRight", 107: "End", 108: "ArrowDown", 109: "PageDown",
	110: "Insert", 111: "Delete", 113: "AudioVolumeMute", 114: "AudioVolumeDown",
	115: "AudioVolumeUp", 116: "Power", 117: "NumpadEqual", 119: "Pause",
	121: "NumpadComma", 122: "Lang1", 123: "Lang2", 124: "IntlYen",
	125: "MetaLeft", 126: "MetaRight", 127: "ContextMenu",
	128: "BrowserStop", 129: "Again", 131: "Undo", 133: "Copy", 134: "Open",
	135: "Paste", 136: "Find", 137: "Cut", 138: "Help", 140: "LaunchApp2",
	142: "Sleep", 143: "WakeUp", 148: "LaunchApp1", 155: "LaunchMail",
	156: "BrowserFavorites", 158: "BrowserBack", 159: "BrowserForward",
	161: "Eject", 163: "MediaTrackNext", 164: "MediaPlayPause",
	165: "MediaTrackPrevious", 166: "MediaStop", 172: "BrowserHome",
	173: "BrowserRefresh", 179: "NumpadParenLeft", 180: "NumpadParenRight",
	183: "F13", 184: "F14", 185: "F15", 186: "F16", 187: "F17", 188: "F18",
	189: "F19", 190: "F20", 191: "F21", 192: "F22", 193: "F23", 194: "F24",
	217: "BrowserSearch", 224: "BrightnessDown", 225: "BrightnessUp",
	226: "MediaSelect",
}

// KeycodeCode returns the DOM code for an X keycode (assuming evdev
// keycodes, as used by Xorg, Xvfb and Xwayland), or "".
func KeycodeCode(kc byte) string {
	return evdevCodes[int(kc)-8]
}
