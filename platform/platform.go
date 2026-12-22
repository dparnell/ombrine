// Package platform is the window-system abstraction of the browser: a
// Window that displays an *image.RGBA back buffer and delivers input
// events. Backends: platform/x11 (pure-Go X11 wire protocol client) and
// platform/headless (in-memory, for tests and screenshots).
//
// All types are defined in an internal package (so that backends can use
// them without an import cycle) and re-exported here as aliases.
package platform

import (
	"errors"
	"os"

	"browser/platform/internal/ptypes"
	"browser/platform/x11"
)

type (
	Window      = ptypes.Window
	Clipboard   = ptypes.Clipboard
	Event       = ptypes.Event
	KeyEvent    = ptypes.KeyEvent
	MouseEvent  = ptypes.MouseEvent
	MouseKind   = ptypes.MouseKind
	WheelEvent  = ptypes.WheelEvent
	ResizeEvent = ptypes.ResizeEvent
	CloseEvent  = ptypes.CloseEvent
	ExposeEvent = ptypes.ExposeEvent
	FocusEvent  = ptypes.FocusEvent
	Mods        = ptypes.Mods
	Cursor      = ptypes.Cursor
)

const (
	ModShift    = ptypes.ModShift
	ModCtrl     = ptypes.ModCtrl
	ModAlt      = ptypes.ModAlt
	ModMeta     = ptypes.ModMeta
	ModAltGraph = ptypes.ModAltGraph
	ModCapsLock = ptypes.ModCapsLock
	ModNumLock  = ptypes.ModNumLock

	MouseMove  = ptypes.MouseMove
	MouseDown  = ptypes.MouseDown
	MouseUp    = ptypes.MouseUp
	MouseEnter = ptypes.MouseEnter
	MouseLeave = ptypes.MouseLeave

	ButtonLeft    = ptypes.ButtonLeft
	ButtonMiddle  = ptypes.ButtonMiddle
	ButtonRight   = ptypes.ButtonRight
	ButtonBack    = ptypes.ButtonBack
	ButtonForward = ptypes.ButtonForward

	ButtonsLeft    = ptypes.ButtonsLeft
	ButtonsRight   = ptypes.ButtonsRight
	ButtonsMiddle  = ptypes.ButtonsMiddle
	ButtonsBack    = ptypes.ButtonsBack
	ButtonsForward = ptypes.ButtonsForward

	DeltaPixel = ptypes.DeltaPixel
	DeltaLine  = ptypes.DeltaLine
	DeltaPage  = ptypes.DeltaPage

	CursorDefault    = ptypes.CursorDefault
	CursorPointer    = ptypes.CursorPointer
	CursorText       = ptypes.CursorText
	CursorWait       = ptypes.CursorWait
	CursorCrosshair  = ptypes.CursorCrosshair
	CursorMove       = ptypes.CursorMove
	CursorProgress   = ptypes.CursorProgress
	CursorHelp       = ptypes.CursorHelp
	CursorNotAllowed = ptypes.CursorNotAllowed
	CursorEWResize   = ptypes.CursorEWResize
	CursorNSResize   = ptypes.CursorNSResize
	CursorNESWResize = ptypes.CursorNESWResize
	CursorNWSEResize = ptypes.CursorNWSEResize
	CursorGrab       = ptypes.CursorGrab
	CursorNone       = ptypes.CursorNone
)

// NumCursors is the number of defined Cursor values.
const NumCursors = ptypes.NumCursors

// CursorFromCSS maps a CSS cursor keyword to a Cursor.
func CursorFromCSS(s string) Cursor { return ptypes.CursorFromCSS(s) }

// ErrNoDisplay is returned by Open when no window system is available.
var ErrNoDisplay = errors.New("platform: no display available ($DISPLAY not set)")

// Open creates a top-level window of the given client size. It uses the
// X11 backend when $DISPLAY is set and returns ErrNoDisplay otherwise.
func Open(title string, w, h int) (Window, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, ErrNoDisplay
	}
	win, err := x11.Open(title, w, h)
	if err != nil {
		return nil, err
	}
	return win, nil
}
