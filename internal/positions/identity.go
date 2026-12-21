package positions

import (
	"bytes"
	"errors"
	"io"
	"os"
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

	// inode is in inode_linux.go, or in inode_other.go on other systems.
	ino, err := inode(fStat)
	if err != nil {
		return Position{}, err
	}

	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Position{}, err
	}

	return Position{
		Inode:  ino,
		Offset: offset,
		Head:   head[:n],
	}, nil
}

// Matches reports whether f is the file that p was saved for: the same inode
// and the same first bytes. The inode alone isn't enough, because Linux gives
// the inode of a deleted file to the next new file.
func (p Position) Matches(f *os.File) (bool, error) {
	now, err := At(f, 0)
	if err != nil {
		return false, err
	}
	// The file may have grown since p was saved, so its head can be longer.
	return now.Inode == p.Inode && bytes.HasPrefix(now.Head, p.Head), nil
}

// StartIn returns where to start reading f: at the saved offset if f is still
// the same file with the same content, and otherwise at 0.
func (p Position) StartIn(f *os.File) (int64, error) {
	same, err := p.Matches(f)
	if err != nil {
		return 0, err
	}
	if !same {
		return 0, nil
	}

	// Same file, but smaller than the offset: it was emptied and written again.
	fStat, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if fStat.Size() < p.Offset {
		return 0, nil
	}
	return p.Offset, nil
}
