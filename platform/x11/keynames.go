package x11

import "browser/platform/internal/keysym"

// KeysymKey returns the DOM key value for a keysym and whether it is a
// printable character (in which case key is that character).
func KeysymKey(ks uint32) (key string, printable bool) { return keysym.Key(ks) }

// KeycodeCode returns the DOM code for an X keycode (assuming evdev
// keycodes, as used by Xorg, Xvfb and Xwayland), or "".
func KeycodeCode(kc byte) string { return keysym.EvdevCode(int(kc) - 8) }
