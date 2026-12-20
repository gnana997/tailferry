package tail

import (
	"context"
	"errors"
	"io"
	"os"
	"time"
)

// FollowFile calls handle for each complete line in the file at path. At the
// end it waits for more, and after a rotation it moves to the new file. It
// returns nil when ctx is cancelled.
func FollowFile(ctx context.Context, path string, interval time.Duration, handle func(line string) error) error {
	for ctx.Err() == nil {
		if err := followOne(ctx, path, interval, handle); err != nil {
			return err
		}
	}
	return nil
}

func followOne(ctx context.Context, path string, interval time.Duration, handle func(line string) error) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	hasRotated := false

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	lr := NewLineReader(f)
	for {

		if ctx.Err() != nil {
			return nil
		}

		line, err := lr.Next()
		if err == nil {
			if err := handle(line); err != nil {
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
