//go:build !windows && !darwin

package platform

import (
	"errors"
	"os"
	"strings"

	"browser/platform/wayland"
	"browser/platform/x11"
)

// Open creates a top-level window of the given client size.
//
// Backend selection: $BROWSER_PLATFORM=x11 or =wayland forces a backend.
// Otherwise Wayland is used when $WAYLAND_DISPLAY is set and the
// compositor accepts the connection, else X11 when $DISPLAY is set, else
// ErrNoDisplay. On X11, w and h are device pixels; on Wayland they are
// logical pixels (the buffer is ScaleFactor times larger, see Scaler).
func Open(title string, w, h int) (Window, error) {
	switch strings.ToLower(os.Getenv("BROWSER_PLATFORM")) {
	case "x11":
		return openX11(title, w, h)
	case "wayland":
		return openWayland(title, w, h)
	case "", "auto":
	default:
		return nil, errors.New("platform: $BROWSER_PLATFORM must be x11 or wayland")
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		win, err := openWayland(title, w, h)
		if err == nil {
			return win, nil
		}
		if os.Getenv("DISPLAY") == "" {
			return nil, err
		}
	}
	if os.Getenv("DISPLAY") == "" {
		return nil, ErrNoDisplay
	}
	return openX11(title, w, h)
}

func openX11(title string, w, h int) (Window, error) {
	win, err := x11.Open(title, w, h)
	if err != nil {
		return nil, err
	}
	return win, nil
}

func openWayland(title string, w, h int) (Window, error) {
	win, err := wayland.Open(title, w, h)
	if err != nil {
		return nil, err
	}
	return win, nil
}
