package download

import (
	"os"
	"path/filepath"
)

// DefaultDir returns the folder for downloads (absolute; it may not exist
// yet): Downloads in the home directory, "" if that is not known.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, "Downloads")
}
