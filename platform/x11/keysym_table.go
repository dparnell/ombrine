package x11

import "browser/platform/internal/keysym"

// The keysym tables live in platform/internal/keysym (shared with the
// Wayland backend); these wrappers keep the package's exported API.

// KeysymToRune converts a keysym to the Unicode character it produces,
// or -1 if it has none.
func KeysymToRune(ks uint32) rune { return keysym.ToRune(ks) }

// RuneToKeysym converts a Unicode character to a keysym.
func RuneToKeysym(r rune) uint32 { return keysym.FromRune(r) }

// keysymCase returns the lowercase and uppercase forms of a keysym.
func keysymCase(ks uint32) (lower, upper uint32) { return keysym.Case(ks) }

func isKeypad(ks uint32) bool { return keysym.IsKeypad(ks) }
