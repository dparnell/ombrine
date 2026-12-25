//go:build rs2

package rs2

import (
	"image"

	"browser/platform/internal/ptypes"
)

// mods are a message's KC_ flags.
func (w *Window) mods(kc uint32) ptypes.Mods {
	var m ptypes.Mods
	if kc&kcShift != 0 {
		m |= ptypes.ModShift
	}
	if kc&kcCtrl != 0 {
		m |= ptypes.ModCtrl
	}
	if kc&kcAlt != 0 {
		m |= ptypes.ModAlt
	}
	if w.altGr {
		m = m&^(ptypes.ModCtrl|ptypes.ModAlt) | ptypes.ModAltGraph
	}
	return m
}

func (w *Window) onMouse(msg, mp1, mp2 uintptr) uintptr {
	_, h := w.Size()
	p := image.Pt(int(int16(low16(mp1))), h-1-int(int16(high16(mp1))))
	kc := high16(mp2)
	e := ptypes.MouseEvent{X: p.X, Y: p.Y, Buttons: w.buttons, Mods: w.mods(kc)}
	if !w.inside {
		w.inside = true
		w.lastPt = image.Pt(-1<<20, 0)
		in := e
		in.Kind = ptypes.MouseEnter
		w.emit(in)
	}
	if msg == wmMouseMove {
		w.applyCursor()
		if p != w.lastPt {
			w.lastPt = p
			w.emit(e)
		}
		return 1
	}
	w.lastPt = p
	n := (msg - wmButton1Down) / 3
	bit := [3]int{ptypes.ButtonsLeft, ptypes.ButtonsRight, ptypes.ButtonsMiddle}[n]
	e.Button = [3]int{ptypes.ButtonLeft, ptypes.ButtonRight, ptypes.ButtonMiddle}[n]
	if (msg-wmButton1Down)%3 == 1 { // up
		if w.buttons&bit == 0 {
			return 1
		}
		w.buttons &^= bit
		if w.buttons == 0 {
			winSetCapture.Call(hwndDesktop, 0)
		}
		e.Kind = ptypes.MouseUp
	} else {
		if w.buttons == 0 {
			winSetCapture.Call(hwndDesktop, w.client)
		}
		w.buttons |= bit
		// (The frame comes to the front with it.)
		winSetFocus.Call(hwndDesktop, w.client)
		e.Kind = ptypes.MouseDown
	}
	e.Buttons = w.buttons
	w.emit(e)
	return 1
}

func (w *Window) leave() {
	if w.inside && w.buttons == 0 {
		w.inside = false
		w.showPointer(true)
		w.emit(ptypes.MouseEvent{X: w.lastPt.X, Y: w.lastPt.Y, Kind: ptypes.MouseLeave})
	}
}

func (w *Window) onWheel(msg, mp1, mp2 uintptr) uintptr {
	c := at[pointl](w.scratch.p, sPts)
	*c = pointl{int32(int16(low16(mp1))), int32(int16(high16(mp1)))}
	winMapWindowPoints.Call(hwndDesktop, w.client, w.scratch.p+sPts, 1)
	_, h := w.Size()
	// Three lines a notch.
	lines := float64(int16(low16(mp2))) / 120 * 3
	e := ptypes.WheelEvent{X: int(c.X), Y: h - 1 - int(c.Y), DeltaMode: ptypes.DeltaLine, Mods: w.mods(high16(mp2))}
	if msg == wmRs2Wheel {
		e.DY = -lines // positive is away from the user, up
	} else {
		e.DX = lines
	}
	w.emit(e)
	return 1
}

// --- Keys ---

func (w *Window) onKey(mp1, mp2 uintptr) {
	fl, ch, vk := low16(mp1), low16(mp2)&0xff, high16(mp2)
	repeat, scan := high16(mp1)&0xff, high16(mp1)>>8
	if fl&kcVirtualKey != 0 && vk == vkAltGr {
		w.altGr = fl&kcKeyUp == 0
	}
	if fl&kcDeadKey != 0 {
		return // it comes with its letter
	}
	e := ptypes.KeyEvent{Down: fl&kcKeyUp == 0, Keycode: scan, Keysym: vk, Mods: w.mods(fl)}
	e.Repeat = e.Down && fl&kcPrevDown != 0
	if fl&kcScanCode != 0 && int(scan) < len(scanCodes) {
		e.Code = scanCodes[scan]
	}
	named, ok := virtualKeys[vk]
	switch {
	case fl&kcVirtualKey != 0 && ok:
		e.Key = named.key
		// The grey keys have the number pad's scan codes.
		if e.Code != "ShiftRight" {
			e.Code = named.code
		}
	case !e.Down:
		// PM does not say which character a key let go was for.
		e.Key = w.keys[scan]
		delete(w.keys, scan)
		if e.Key == "" {
			return
		}
	case ch >= 0x20 && ch != 0x7f:
		e.Key = cp().decode([]byte{byte(ch)})
		if e.Mods&(ptypes.ModCtrl|ptypes.ModAlt) == 0 {
			e.Text = e.Key
		}
		w.keys[scan] = e.Key
	case ch != 0 && fl&kcCtrl != 0: // Ctrl+A as 1
		e.Key = string(rune(ch | 0x60))
		w.keys[scan] = e.Key
	default:
		return
	}
	w.emit(e)
	if e.Down {
		for range min(repeat, 32) - min(repeat, 1) { // keys that waited while we were busy
			e.Repeat = true
			w.emit(e)
		}
	}
}

// keepKey reports whether the page's window keeps a key that PM would take
// for an accelerator of the frame: F1 and F10 are the browser's. mp1 is a
// QMSG in the 32-bit form.
func (w *Window) keepKey(mp1 uintptr) bool {
	q := at[[4]uint32](mp1, 0)
	if q[1] != wmChar || q[2]&kcVirtualKey == 0 || q[2]&(kcAlt|kcCtrl) != 0 {
		return false
	}
	vk := q[3] >> 16
	return vk == vkF1 || vk == vkF1+9
}

const (
	vkAltGr = 0x0c
	vkF1    = 0x20
)

type namedKey struct{ key, code string }

var virtualKeys = map[uint32]namedKey{
	0x05: {"Backspace", "Backspace"}, 0x06: {"Tab", "Tab"}, 0x07: {"Tab", "Tab"},
	0x08: {"Enter", "Enter"}, 0x09: {"Shift", "ShiftLeft"}, 0x0a: {"Control", "ControlLeft"},
	0x0b: {"Alt", "AltLeft"}, vkAltGr: {"AltGraph", "AltRight"}, 0x0d: {"Pause", "Pause"},
	0x0e: {"CapsLock", "CapsLock"}, 0x0f: {"Escape", "Escape"},
	0x11: {"PageUp", "PageUp"}, 0x12: {"PageDown", "PageDown"}, 0x13: {"End", "End"}, 0x14: {"Home", "Home"},
	0x15: {"ArrowLeft", "ArrowLeft"}, 0x16: {"ArrowUp", "ArrowUp"}, 0x17: {"ArrowRight", "ArrowRight"}, 0x18: {"ArrowDown", "ArrowDown"},
	0x19: {"PrintScreen", "PrintScreen"}, 0x1a: {"Insert", "Insert"}, 0x1b: {"Delete", "Delete"},
	0x1c: {"ScrollLock", "ScrollLock"}, 0x1d: {"NumLock", "NumLock"}, 0x1e: {"Enter", "NumpadEnter"},
	vkF1: {"F1", "F1"}, 0x21: {"F2", "F2"}, 0x22: {"F3", "F3"}, 0x23: {"F4", "F4"}, 0x24: {"F5", "F5"}, 0x25: {"F6", "F6"},
	0x26: {"F7", "F7"}, 0x27: {"F8", "F8"}, 0x28: {"F9", "F9"}, 0x29: {"F10", "F10"}, 0x2a: {"F11", "F11"}, 0x2b: {"F12", "F12"},
}

// scanCodes are the DOM's names of the keys by scan code (set 1).
var scanCodes = [...]string{"", "Escape", "Digit1", "Digit2", "Digit3", "Digit4", "Digit5", "Digit6", "Digit7", "Digit8", "Digit9", "Digit0", "Minus", "Equal", "Backspace", "Tab",
	"KeyQ", "KeyW", "KeyE", "KeyR", "KeyT", "KeyY", "KeyU", "KeyI", "KeyO", "KeyP", "BracketLeft", "BracketRight", "Enter", "ControlLeft",
	"KeyA", "KeyS", "KeyD", "KeyF", "KeyG", "KeyH", "KeyJ", "KeyK", "KeyL", "Semicolon", "Quote", "Backquote", "ShiftLeft", "Backslash",
	"KeyZ", "KeyX", "KeyC", "KeyV", "KeyB", "KeyN", "KeyM", "Comma", "Period", "Slash", "ShiftRight", "NumpadMultiply", "AltLeft", "Space", "CapsLock",
	"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "NumLock", "ScrollLock",
	"Numpad7", "Numpad8", "Numpad9", "NumpadSubtract", "Numpad4", "Numpad5", "Numpad6", "NumpadAdd", "Numpad1", "Numpad2", "Numpad3", "Numpad0", "NumpadDecimal",
	"PrintScreen", "", "IntlBackslash", "F11", "F12"}

// --- The pointer ---

const (
	sptrArrow = 1
	sptrText  = 2
	sptrWait  = 3
	sptrMove  = 5
	sptrNWSE  = 6
	sptrNESW  = 7
	sptrWE    = 8
	sptrNS    = 9
	sptrNo    = 18
	sptrHand  = 43 // rs2's own
)

func pointerFor(c ptypes.Cursor) uintptr {
	switch c {
	case ptypes.CursorPointer:
		return sptrHand
	case ptypes.CursorText, ptypes.CursorVerticalText:
		return sptrText
	case ptypes.CursorWait, ptypes.CursorProgress:
		return sptrWait
	case ptypes.CursorMove, ptypes.CursorAllScroll, ptypes.CursorGrab, ptypes.CursorGrabbing:
		return sptrMove
	case ptypes.CursorNotAllowed, ptypes.CursorNoDrop:
		return sptrNo
	case ptypes.CursorEWResize, ptypes.CursorEResize, ptypes.CursorWResize, ptypes.CursorColResize:
		return sptrWE
	case ptypes.CursorNSResize, ptypes.CursorNResize, ptypes.CursorSResize, ptypes.CursorRowResize:
		return sptrNS
	case ptypes.CursorNESWResize, ptypes.CursorNEResize, ptypes.CursorSWResize:
		return sptrNESW
	case ptypes.CursorNWSEResize, ptypes.CursorNWResize, ptypes.CursorSEResize:
		return sptrNWSE
	}
	return sptrArrow
}

// SetCursor sets the pointer's shape over the window.
func (w *Window) SetCursor(c ptypes.Cursor) {
	if c < 0 || int(c) >= ptypes.NumCursors {
		c = ptypes.CursorDefault
	}
	if ptypes.Cursor(w.cursor.Swap(int32(c))) == c {
		return
	}
	w.do(func() {
		if w.inside {
			w.applyCursor()
		}
	})
}

func (w *Window) applyCursor() {
	c := ptypes.Cursor(w.cursor.Load())
	w.showPointer(c != ptypes.CursorNone)
	if c != ptypes.CursorNone {
		winSetPointer.Call(hwndDesktop, uintptr(u32(winQuerySysPointer, hwndDesktop, pointerFor(c), 0)))
	}
}

func (w *Window) showPointer(on bool) {
	if on == w.noPointer {
		w.noPointer = !on
		v := uintptr(0)
		if on {
			v = 1
		}
		winShowPointer.Call(hwndDesktop, v)
	}
}
