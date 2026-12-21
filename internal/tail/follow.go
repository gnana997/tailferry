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

	start, err := catchUp(ctx, logger, path, start, handle)
	if err != nil {
		return err
	}
	for ctx.Err() == nil {
		if err := followOne(ctx, logger, path, interval, start, handle); err != nil {
			return err
		}
		start = positions.Position{}
	}
	return nil
}

func followOne(ctx context.Context, logger *slog.Logger, path string, interval time.Duration, start positions.Position, handle func(line string, pos positions.Position) error) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	hasRotated := false

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	pos, err := positions.At(f, 0)
	if err != nil {
		return err
	}

	startAt, err := start.StartIn(f)
	if err != nil {
		return err
	}
	// Inode 0 means there was no saved position, so there is nothing to warn
	// about. catchUp already handled a rotation, so this is a file that got
	// shorter while tailferry was stopped.
	if start.Inode != 0 && startAt == 0 && start.Offset > 0 {
		logger.Warn("saved position doesn't fit the file any more, reading from the start",
			"saved_inode", start.Inode, "saved_offset", start.Offset, "inode", pos.Inode)
	}
	logger.Info("reading file", "inode", pos.Inode, "offset", startAt)

	_, err = f.Seek(startAt, io.SeekStart)
	if err != nil {
		return err
	}

	lr := NewLineReader(f, startAt)
	for {

		if ctx.Err() != nil {
			return nil
		}

		line, err := lr.Next()
		if err == nil {
			if len(pos.Head) < positions.HeadSize && int64(len(pos.Head)) < lr.Offset() {
				currPos, err := positions.At(f, 0)
				if err != nil {
					return err
				}
				if !bytes.HasPrefix(currPos.Head, pos.Head) {
					return nil
				}
				pos.Head = currPos.Head
			}
			if err := handle(line, positions.Position{
				Inode:  pos.Inode,
				Head:   pos.Head,
				Offset: lr.Offset(),
			}); err != nil {
				return err
			}
			continue
		} else if errors.Is(err, io.EOF) {
			hasShrunk, err := shrunk(f)
			if err != nil {
				return err
			}
			if hasShrunk {
				logger.Warn("file got shorter, reading it again from the start", "inode", pos.Inode)
				return nil
			}
			if hasRotated {
				logger.Info("finished the rotated file, moving to the new one", "old_inode", pos.Inode, "offset", lr.Offset())
				return nil
			}
			hasRotated, err = rotated(f, path)
			if err != nil {
				return err
			}
		} else {
			return err
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
