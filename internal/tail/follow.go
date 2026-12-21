package tail

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/gnana997/tailferry/internal/positions"
)

// FollowFile calls handle for each complete line in the file at path. At the
// end it waits for more, and after a rotation it moves to the new file. It
// returns nil when ctx is cancelled. Rotations and other events that the caller
// can't see are reported to logger.
//
// start is the position saved before the last stop. If path was rotated since
// then, FollowFile first reads the rest of the rotated files (see catchUp).
func FollowFile(ctx context.Context, logger *slog.Logger, path string, interval time.Duration, start positions.Position, handle func(line string, pos positions.Position) error) error {
	// Every message from here on says which file it is about.
	logger = logger.With("path", path)

	// catchUp and followOne take turns. followOne says where it stopped, and
	// catchUp reads every rotated file newer than that before path is followed
	// again. So no rotated file is skipped, however many rotations happen
	// between two looks at path.
	var err error
	for ctx.Err() == nil {
		start, err = catchUp(ctx, logger, path, start, handle)
		if err != nil {
			return err
		}
		start, err = followOne(ctx, logger, path, interval, start, handle)
		if err != nil {
			return err
		}
	}
	return nil
}

// followOne follows the file at path from start until it is rotated away,
// replaced or shrunk, or ctx is cancelled. It returns the position catchUp
// should continue from:
//
//   - path was rotated: where reading stopped in the old file, so catchUp
//     reads the rotated files newer than it;
//   - path wasn't the file of start when opened (it was rotated just
//     before): start itself, so catchUp finds where that file went;
//   - otherwise the zero Position: nothing to catch up, read path from 0.
func followOne(ctx context.Context, logger *slog.Logger, path string, interval time.Duration, start positions.Position, handle func(line string, pos positions.Position) error) (positions.Position, error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	hasRotated := false

	f, err := os.Open(path)
	if err != nil {
		return positions.Position{}, err
	}
	defer func() { _ = f.Close() }()

	pos, err := positions.At(f, 0)
	if err != nil {
		return positions.Position{}, err
	}

	// catchUp found that path was the file of start, but the kubelet may have
	// rotated it before the Open above. Then start's file is a rotated file
	// now, and catchUp must read it.
	if start.Inode != 0 {
		same, err := start.Matches(f)
		if err != nil {
			return positions.Position{}, err
		}
		if !same {
			return start, nil
		}
	}

	startAt, err := start.StartIn(f)
	if err != nil {
		return positions.Position{}, err
	}
	// Inode 0 means there was no saved position, so there is nothing to warn
	// about. The file is the right one (checked above), so it got shorter
	// while tailferry was stopped.
	if start.Inode != 0 && startAt == 0 && start.Offset > 0 {
		logger.Warn("saved position doesn't fit the file any more, reading from the start",
			"saved_inode", start.Inode, "saved_offset", start.Offset, "inode", pos.Inode)
	}
	logger.Info("reading file", "inode", pos.Inode, "offset", startAt)

	_, err = f.Seek(startAt, io.SeekStart)
	if err != nil {
		return positions.Position{}, err
	}

	lr := NewLineReader(f, startAt)
	for {

		if ctx.Err() != nil {
			return positions.Position{}, nil
		}

		line, err := lr.Next()
		if err == nil {
			if len(pos.Head) < positions.HeadSize && int64(len(pos.Head)) < lr.Offset() {
				currPos, err := positions.At(f, 0)
				if err != nil {
					return positions.Position{}, err
				}
				// Different first bytes: the file was emptied and written
				// again, so read it from the start. Nothing to catch up.
				if !bytes.HasPrefix(currPos.Head, pos.Head) {
					return positions.Position{}, nil
				}
				pos.Head = currPos.Head
			}
			pos.Offset = lr.Offset()
			if err := handle(line, pos); err != nil {
				return positions.Position{}, err
			}
			continue
		} else if errors.Is(err, io.EOF) {
			hasShrunk, err := shrunk(f)
			if err != nil {
				return positions.Position{}, err
			}
			if hasShrunk {
				logger.Warn("file got shorter, reading it again from the start", "inode", pos.Inode)
				return positions.Position{}, nil
			}
			if hasRotated {
				logger.Info("finished the rotated file, moving to the new one", "old_inode", pos.Inode, "offset", lr.Offset())
				// pos.Offset is only set after a line; this file may have had
				// none since start.
				pos.Offset = lr.Offset()
				return pos, nil
			}
			hasRotated, err = rotated(f, path)
			if err != nil {
				return positions.Position{}, err
			}
		} else {
			return positions.Position{}, err
		}

		select {
		case <-ctx.Done():
			return positions.Position{}, nil
		case <-ticker.C:
		}
	}
}
