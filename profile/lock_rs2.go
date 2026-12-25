package profile

import (
	"errors"
	"os"

	"browser/internal/os2"
)

// lockDir opens dir/lock with a sharing mode that denies it to everybody
// else, which ends when the file is closed or the process has ended.
func lockDir(dir string) (*os.File, error) {
	f, err := os2.OpenAlone(dir + `\lock`)
	if errors.Is(err, os2.ErrShared) {
		return nil, ErrLocked
	}
	return f, err
}

// lockSurvivesRename is false: OS/2 does not rename a directory with an
// open file in it (migrateLegacy closes the lock first).
const lockSurvivesRename = false
