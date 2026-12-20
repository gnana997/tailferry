package positions

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// HeadSize is how many bytes from the start of a file we keep to recognise it.
const HeadSize = 64

// At describes the open file f, with offset as the place to continue.
func At(f *os.File, offset int64) (Position, error) {
	head := make([]byte, HeadSize)
	fStat, err := f.Stat()
	if err != nil {
		return Position{}, err
	}

	stat, ok := fStat.Sys().(*syscall.Stat_t)
	if !ok {
		return Position{}, fmt.Errorf("no inode for %s", f.Name())
	}

	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Position{}, err
	}

	return Position{
		Inode:  stat.Ino,
		Offset: offset,
		Head:   head[:n],
	}, nil
}

// StartIn returns where to start reading f: at the saved offset if f is still
// the same file with the same content, and otherwise at 0.
func (p Position) StartIn(f *os.File) (int64, error) {
	fStat, err := f.Stat()
	if err != nil {
		return 0, err
	}
	pos, err := At(f, p.Offset)
	if err != nil {
		return 0, err
	}

	if pos.Inode != p.Inode || !bytes.HasPrefix(pos.Head, p.Head) || fStat.Size() < p.Offset {
		return 0, nil
	}

	return p.Offset, nil
}
