package tail

import (
	"errors"
	"io"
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

// shrunk reports whether f is now smaller than what was already read from it.
// Use it only at the end of the file, because the reader reads ahead
func shrunk(f *os.File) (bool, error) {
	fStat, err := f.Stat()
	if err != nil {
		return false, err
	}

	offset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return false, err
	}

	if fStat.Size() < offset {
		return true, nil
	}
	return false, nil
}
