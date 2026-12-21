package tail

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gnana997/tailferry/internal/positions"
)

// catchUp reads the lines that were rotated away while tailferry was stopped.
//
// If path is still the file that start was saved for, there is nothing to catch
// up, and catchUp returns start for followOne to continue from. Otherwise it
// finds the rotated file that start belongs to, reads it from the saved offset,
// then reads every newer rotated file, and returns the zero Position: path is a
// new file, so it is read from the beginning.
//
// If the saved file is gone, for example because the kubelet already
// compressed it, its unread lines are lost. catchUp warns and reads every
// rotated file that is left, because stopping would lose those lines as well.
func catchUp(ctx context.Context, logger *slog.Logger, path string, start positions.Position, handle func(line string, pos positions.Position) error) (positions.Position, error) {
	// Inode 0 means nothing was saved, so there is nothing to catch up.
	if start.Inode == 0 {
		return start, nil
	}
	current, err := isSavedFile(path, start)
	if err != nil {
		return positions.Position{}, err
	}
	if current {
		return start, nil
	}

	name, err := findSavedFile(path, start)
	if err != nil {
		return positions.Position{}, err
	}
	if name == "" {
		logger.Warn("the file of the saved position is gone, its unread lines are lost",
			"saved_inode", start.Inode, "saved_offset", start.Offset)
		// The kubelet compresses and removes the oldest files first, so every
		// rotated file still here is newer than the lost one: none of it was
		// sent yet. Read them all, from the start.
		start = positions.Position{}
		name, err = nextRotatedFile(path, "")
		if err != nil {
			return positions.Position{}, err
		}
	}

	for name != "" {
		if err := readToEnd(ctx, logger, name, start, handle); err != nil {
			return positions.Position{}, err
		}
		if ctx.Err() != nil {
			return positions.Position{}, nil
		}
		// Only the first file continues from the saved offset.
		start = positions.Position{}

		// List the folder again instead of using the first list: the kubelet
		// may have rotated path while we were reading, and then the file that
		// was path is now a rotated file newer than name.
		name, err = nextRotatedFile(path, name)
		if err != nil {
			return positions.Position{}, err
		}
	}
	return positions.Position{}, nil
}

// rotatedFiles returns the rotated files of path that can still be read as
// text, oldest first. The kubelet names them like "0.log.20261221-135610", so
// sorting by name sorts by time. It leaves out the compressed ones (".gz") and
// the ones it is compressing right now (".tmp").
func rotatedFiles(path string) ([]string, error) {
	names, err := filepath.Glob(path + ".*")
	if err != nil {
		return nil, err
	}
	var plain []string
	for _, name := range names {
		if strings.HasSuffix(name, ".gz") || strings.HasSuffix(name, ".tmp") {
			continue
		}
		plain = append(plain, name)
	}
	// Glob returns the names sorted today, but its documentation doesn't
	// promise it, and the catch-up depends on the order. So sort them here.
	slices.Sort(plain)
	return plain, nil
}

// findSavedFile returns the name of the rotated file of path that start was
// saved for, or "" if there is none.
func findSavedFile(path string, start positions.Position) (string, error) {
	names, err := rotatedFiles(path)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		same, err := isSavedFile(name, start)
		if err != nil {
			return "", err
		}
		if same {
			return name, nil
		}
	}
	return "", nil
}

// nextRotatedFile returns the oldest rotated file of path that is newer than
// done, or "" if there is none. With done "", it returns the oldest one.
func nextRotatedFile(path, done string) (string, error) {
	names, err := rotatedFiles(path)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if name > done {
			return name, nil
		}
	}
	return "", nil
}

// isSavedFile reports whether the file at name is the file p was saved for.
// A file that doesn't exist (any more) isn't.
//
// It is a function of its own so that the defer closes the file when it
// returns. A defer inside the loop in findSavedFile would keep every file
// open until findSavedFile returned.
func isSavedFile(name string, p positions.Position) (bool, error) {
	f, err := os.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	return p.Matches(f)
}

// readToEnd calls handle for each complete line of the rotated file at name.
// It starts at start's offset if start was saved for this file, and otherwise
// at the beginning. A rotated file doesn't grow, so unlike followOne it stops
// at the end instead of waiting. It returns nil at the end, and when ctx is
// cancelled.
func readToEnd(ctx context.Context, logger *slog.Logger, name string, start positions.Position, handle func(line string, pos positions.Position) error) error {
	f, err := os.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		// The kubelet can compress and remove it between listing and opening.
		logger.Warn("rotated file was removed before it was read, its lines are lost", "file", name)
		return nil
	}
	if err != nil {
		return err
	}
	// Once it is open, the file stays readable even if it is removed now.
	defer func() { _ = f.Close() }()

	pos, err := positions.At(f, 0)
	if err != nil {
		return err
	}
	startAt, err := start.StartIn(f)
	if err != nil {
		return err
	}
	logger.Info("catching up on rotated file", "file", name, "inode", pos.Inode, "offset", startAt)

	if _, err := f.Seek(startAt, io.SeekStart); err != nil {
		return err
	}
	lr := NewLineReader(f, startAt)
	for ctx.Err() == nil {
		line, err := lr.Next()
		if errors.Is(err, io.EOF) {
			// A half line at the very end is dropped, as followOne does
			// after a rotation: the runtime writes whole lines, so it
			// can only be a broken file.
			return nil
		}
		if err != nil {
			return err
		}
		pos.Offset = lr.Offset()
		if err := handle(line, pos); err != nil {
			return err
		}
	}
	return nil
}
