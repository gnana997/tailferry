package tail

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/gnana997/tailferry/internal/positions"
)

// FollowFile calls handle for each complete line in the file at path. At the
// end it waits for more, and after a rotation it moves to the new file. It
// returns nil when ctx is cancelled.
func FollowFile(ctx context.Context, path string, interval time.Duration, start positions.Position, handle func(line string, pos positions.Position) error) error {
	for ctx.Err() == nil {
		if err := followOne(ctx, path, interval, start, handle); err != nil {
			return err
		}
		start = positions.Position{}
	}
	return nil
}

func followOne(ctx context.Context, path string, interval time.Duration, start positions.Position, handle func(line string, pos positions.Position) error) error {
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
			if hasShrunk || hasRotated {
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
