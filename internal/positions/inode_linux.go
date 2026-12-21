package positions

import (
	"fmt"
	"os"
	"syscall"
)

// The "_linux" at the end of this file's name means Go only builds it for
// Linux, as if it started with "//go:build linux".

// inode returns the inode number of the file fi describes.
func inode(fi os.FileInfo) (uint64, error) {
	stat, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("no inode for %s", fi.Name())
	}
	return stat.Ino, nil
}
