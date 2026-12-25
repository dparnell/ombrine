package profile

import "browser/internal/os2"

// diskSpace reports the size of the drive holding path and the bytes
// free on it.
func diskSpace(path string) (total, free int64, ok bool) { return os2.DiskSpace(path) }
