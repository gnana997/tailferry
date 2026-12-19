package tail

import (
	"context"
	"errors"
	"io"
	"time"
)

// Follow calls handle for each complete line from r. At the end of the file it
// waits and looks again, until ctx is cancelled.
func Follow(ctx context.Context, r io.Reader, interval time.Duration, handle func(line string) error) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	lr := NewLineReader(r)
	for {

		if ctx.Err() != nil {
			return nil
		}

		line, err := lr.Next()
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}

		if err == nil {
			if err := handle(line); err != nil {
				return err
			}
			continue
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
