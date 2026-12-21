//go:build !linux

package positions

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// inode is the version for every system except Linux. tailferry runs on
// Kubernetes nodes, which are Linux, so it only says that it can't work here.
// Having it lets the rest of the code build on a Mac or Windows laptop.
func inode(os.FileInfo) (uint64, error) {
	return 0, fmt.Errorf("%w: tailferry needs inode numbers, which it only reads on Linux, not %s",
		errors.ErrUnsupported, runtime.GOOS)
}
