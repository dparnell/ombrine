package gctune

import "browser/internal/os2"

// physicalMemory returns the computer's memory in bytes (0 if unknown).
func physicalMemory() int64 { return os2.Memory() }
