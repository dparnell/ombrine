//go:build rs2

package platform

import "browser/platform/rs2"

// Open creates a Presentation Manager window whose client area is w×h
// pels (see Scaler).
func Open(title string, w, h int) (Window, error) {
	return OpenWith(title, w, h, OpenOptions{})
}

// OpenWith is Open at a saved placement: the client area's top left at
// o.X, o.Y, fitted into the work area, and maximized when o.Maximized.
func OpenWith(title string, w, h int, o OpenOptions) (Window, error) {
	win, err := rs2.OpenWith(title, w, h, o)
	if err != nil {
		return nil, err
	}
	return win, nil
}
