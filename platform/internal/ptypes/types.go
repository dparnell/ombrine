// Package ptypes holds the window-system-neutral types shared by package
// platform and its backends (platform/x11, platform/headless). Package
// platform re-exports every identifier here via type aliases; import
// browser/platform instead of this package.
package ptypes

import (
	"fmt"
	"image"
)

// Window is a top-level native window that displays a caller-owned RGBA
// back buffer.
type Window interface {
	// Size returns the current client-area size in device pixels.
	Size() (w, h int)
	// Present copies the dirty rectangle of img to the screen. img is the
	// caller's back buffer (double buffering is the caller's business);
	// its origin corresponds to the window's top-left corner. Alpha is
	// ignored (the image is treated as opaque).
	Present(img *image.RGBA, dirty image.Rectangle) error
	SetTitle(title string)
	SetCursor(c Cursor)
	// Events returns the event stream. It is closed after Close or when
	// the connection to the window system is lost.
	Events() <-chan Event
	Close() error
}

// Clipboard is optionally implemented by windows that can access the
// system clipboard (CLIPBOARD selection on X11).
type Clipboard interface {
	ReadClipboard() (string, error)
	WriteClipboard(text string) error
}

// Mods is a bit set of modifier keys held during an input event.
type Mods uint8

const (
	ModShift Mods = 1 << iota
	ModCtrl
	ModAlt
	ModMeta // Super / Windows / Command key
	ModAltGraph
	ModCapsLock
	ModNumLock
)

func (m Mods) Shift() bool { return m&ModShift != 0 }
func (m Mods) Ctrl() bool  { return m&ModCtrl != 0 }
func (m Mods) Alt() bool   { return m&ModAlt != 0 }
func (m Mods) Meta() bool  { return m&ModMeta != 0 }

func (m Mods) String() string {
	names := []string{"Shift", "Ctrl", "Alt", "Meta", "AltGraph", "CapsLock", "NumLock"}
	s := ""
	for i, n := range names {
		if m&(1<<i) != 0 {
			if s != "" {
				s += "+"
			}
			s += n
		}
	}
	if s == "" {
		return "none"
	}
	return s
}

// Event is one of the *Event types below (always passed by value).
type Event interface{ isEvent() }

// KeyEvent reports a key press or release.
//
// Key is the DOM KeyboardEvent.key value: the produced character for
// printable keys ("a", "A", "é", " ") or a named key value ("Enter",
// "ArrowLeft", "Backspace", "F5", "Shift", "Unidentified").
// Code is the DOM KeyboardEvent.code value naming the physical key
// ("KeyA", "Digit1", "Enter", "ShiftLeft"), or "" if unknown.
// Text is the text the key inserts, if any: it is empty for releases,
// for non-printable keys (Enter, Tab, arrows, ...) and when Ctrl, Alt or
// Meta is held (shortcuts).
type KeyEvent struct {
	Key    string
	Code   string
	Text   string
	Mods   Mods
	Down   bool
	Repeat bool
	// Keycode/Keysym are the raw backend values (X11 keycode and keysym);
	// zero for synthetic events. Useful for debugging.
	Keycode uint32
	Keysym  uint32
}

// MouseKind distinguishes mouse events.
type MouseKind uint8

const (
	MouseMove MouseKind = iota
	MouseDown
	MouseUp
	MouseEnter
	MouseLeave
)

func (k MouseKind) String() string {
	switch k {
	case MouseMove:
		return "move"
	case MouseDown:
		return "down"
	case MouseUp:
		return "up"
	case MouseEnter:
		return "enter"
	case MouseLeave:
		return "leave"
	}
	return fmt.Sprintf("MouseKind(%d)", uint8(k))
}

// DOM MouseEvent.button values.
const (
	ButtonLeft    = 0
	ButtonMiddle  = 1
	ButtonRight   = 2
	ButtonBack    = 3
	ButtonForward = 4
)

// DOM MouseEvent.buttons bits.
const (
	ButtonsLeft    = 1
	ButtonsRight   = 2
	ButtonsMiddle  = 4
	ButtonsBack    = 8
	ButtonsForward = 16
)

// MouseEvent reports pointer motion, button presses and crossing.
// X, Y are window-relative device pixels. Button is the DOM button
// number of the button that changed (for MouseDown/MouseUp; 0 otherwise);
// Buttons is the DOM bitmask of buttons held *after* the event.
type MouseEvent struct {
	X, Y    int
	Button  int
	Buttons int
	Mods    Mods
	Kind    MouseKind
}

// Wheel delta modes (DOM WheelEvent.deltaMode).
const (
	DeltaPixel = 0
	DeltaLine  = 1
	DeltaPage  = 2
)

// WheelEvent reports scrolling. Positive DY scrolls down (content moves
// up), positive DX scrolls right, as in the DOM.
type WheelEvent struct {
	X, Y      int
	DX, DY    float64
	DeltaMode int
	Mods      Mods
}

// ResizeEvent reports a new client-area size.
type ResizeEvent struct{ W, H int }

// CloseEvent reports that the user asked to close the window.
type CloseEvent struct{}

// ExposeEvent reports that a region needs to be repainted (the backend
// keeps no copy of the contents). Present the given rect (or everything).
type ExposeEvent struct{ Rect image.Rectangle }

// FocusEvent reports keyboard focus changes.
type FocusEvent struct{ Focused bool }

func (KeyEvent) isEvent()    {}
func (MouseEvent) isEvent()  {}
func (WheelEvent) isEvent()  {}
func (ResizeEvent) isEvent() {}
func (CloseEvent) isEvent()  {}
func (ExposeEvent) isEvent() {}
func (FocusEvent) isEvent()  {}

// Cursor selects the mouse pointer shape (subset of CSS cursor values).
type Cursor int

const (
	CursorDefault Cursor = iota
	CursorPointer
	CursorText
	CursorWait
	CursorCrosshair
	CursorMove
	CursorProgress
	CursorHelp
	CursorNotAllowed
	CursorEWResize
	CursorNSResize
	CursorNESWResize
	CursorNWSEResize
	CursorGrab
	CursorNone
	numCursors
)

// NumCursors is the number of defined Cursor values.
const NumCursors = int(numCursors)

var cursorNames = [...]string{"default", "pointer", "text", "wait", "crosshair", "move",
	"progress", "help", "not-allowed", "ew-resize", "ns-resize", "nesw-resize",
	"nwse-resize", "grab", "none"}

func (c Cursor) String() string {
	if c >= 0 && int(c) < len(cursorNames) {
		return cursorNames[c]
	}
	return fmt.Sprintf("Cursor(%d)", int(c))
}

// CursorFromCSS maps a CSS cursor keyword to a Cursor (CursorDefault for
// unknown values; "auto" is also CursorDefault).
func CursorFromCSS(s string) Cursor {
	switch s {
	case "pointer":
		return CursorPointer
	case "text", "vertical-text":
		return CursorText
	case "wait":
		return CursorWait
	case "crosshair", "cell":
		return CursorCrosshair
	case "move", "all-scroll":
		return CursorMove
	case "progress":
		return CursorProgress
	case "help", "context-menu":
		return CursorHelp
	case "not-allowed", "no-drop":
		return CursorNotAllowed
	case "ew-resize", "col-resize", "e-resize", "w-resize":
		return CursorEWResize
	case "ns-resize", "row-resize", "n-resize", "s-resize":
		return CursorNSResize
	case "nesw-resize", "ne-resize", "sw-resize":
		return CursorNESWResize
	case "nwse-resize", "nw-resize", "se-resize":
		return CursorNWSEResize
	case "grab", "grabbing":
		return CursorGrab
	case "none":
		return CursorNone
	}
	return CursorDefault
}

// ScaleEvent reports that the window's device scale factor changed (the
// ratio of device pixels to logical/CSS pixels: 1 on a standard display,
// 2 on a HiDPI one, possibly fractional, e.g. 1.25). It is followed by a
// ResizeEvent when the device-pixel size changed as a result.
type ScaleEvent struct{ Scale float64 }

func (ScaleEvent) isEvent() {}

// Scaler is optionally implemented by windows that know the display's
// scale factor (X11: Xft.dpi/96 from RESOURCE_MANAGER, overridable with
// $BROWSER_SCALE; Wayland: wl_output / preferred buffer scale /
// fractional-scale-v1). Size, mouse coordinates, wheel pixel deltas and
// Present all stay in device pixels; the browser should set its device
// pixel ratio to ScaleFactor and lay out at Size()/ScaleFactor CSS px.
type Scaler interface {
	ScaleFactor() float64
}

// Fullscreener is optionally implemented by windows that can switch to
// fullscreen (X11: _NET_WM_STATE_FULLSCREEN; Wayland:
// xdg_toplevel.set_fullscreen). The change is asynchronous: a
// ResizeEvent follows when the window manager applies it.
type Fullscreener interface {
	SetFullscreen(on bool) error
	IsFullscreen() bool
}

// PrimarySelection is optionally implemented by windows that support the
// PRIMARY selection (X11 PRIMARY, Wayland primary-selection-unstable-v1):
// text selected with the mouse, pasted with a middle click. Write it when
// the user selects text; read it on middle-button MouseDown.
type PrimarySelection interface {
	ReadPrimary() (string, error)
	WritePrimary(text string) error
}

// Iconer is optionally implemented by windows that can change their
// window icon (X11 _NET_WM_ICON). Backends set a built-in default icon.
type Iconer interface {
	SetIcon(img image.Image) error
}
