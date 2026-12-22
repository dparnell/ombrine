//go:build windows

package platform

import "browser/platform/windows"

// Open creates a top-level Win32 window whose client area is w×h device
// pixels (the process is per-monitor DPI aware; see Scaler).
func Open(title string, w, h int) (Window, error) {
	win, err := windows.Open(title, w, h)
	if err != nil {
		return nil, err
	}
	return win, nil
}
