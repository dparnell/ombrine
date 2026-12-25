//go:build rs2

package platform

// nativeCapture: no cameras, microphones or screens yet.
func nativeCapture() CaptureBackend { return noCapture{} }

// osAccessibilityPrefs: OS/2 has no such settings.
func osAccessibilityPrefs() (AccessibilityPrefs, bool) { return AccessibilityPrefs{}, false }

func osWatchAccessibility(check func()) func() { return func() {} }
