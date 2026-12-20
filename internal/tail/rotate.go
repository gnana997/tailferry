package tail

import (
	"errors"
	"io/fs"
	"os"
)

// rotated reports whether path now belongs to a different file than f.
// A missing path isn't a rotation yet, because the new file may still come.
func rotated(f *os.File, path string) (bool, error) {

	pathStat, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}

	openFileStat, err := f.Stat()
	if err != nil {
		return false, err
	}

	return !os.SameFile(pathStat, openFileStat), nil

}
