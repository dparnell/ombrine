package download

import "browser/internal/os2"

// moveNoReplace renames tmp to target unless target exists: DosMove never
// replaces a file.
func moveNoReplace(tmp, target string) error { return os2.Move(tmp, target) }
