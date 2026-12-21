package tail

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gnana997/tailferry/internal/positions"
)

// discard is a logger that throws every message away, for tests that don't
// check the logs.
var discard = slog.New(slog.DiscardHandler)

func TestFollowReadsNewLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		w, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []string
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(line string, _ positions.Position) error {
				got = append(got, line)
				return nil
			})
		}()

		_, err = w.WriteString("one\ntw")
		if err != nil {
			t.Errorf("unable to write follow line: %q", err)
		}
		time.Sleep(time.Second)

		_, err = w.WriteString("o\n\nthree\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(time.Second)

		cancel()

		if err := <-done; err != nil {
			t.Errorf("Follow returned an error: %v", err)
		}

		want := []string{"one", "two", "", "three"}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestFollowStopsWhileBusy(t *testing.T) {
	path := writeManyLines(t, 100)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	handled := 0
	err := FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(_ string, _ positions.Position) error {
		handled++
		if handled == 5 {
			cancel()
		}
		return nil
	})
	if err != nil {
		t.Errorf("FollowFile returned an error: %v", err)
	}

	// 95 lines are still waiting in the file, but nobody wants them any more.
	if handled != 5 {
		t.Errorf("handled %d lines, want 5", handled)
	}
}

func TestFollowReturnsHandleError(t *testing.T) {
	path := writeManyLines(t, 100)
	// The timeout ends the test if FollowFile ignores the error and keeps waiting.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	errDisk := errors.New("disk full")
	handled := 0
	err := FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(_ string, _ positions.Position) error {
		handled++
		if handled == 5 {
			return errDisk
		}
		return nil
	})
	if !errors.Is(err, errDisk) {
		t.Errorf("got error %v, want %v", err, errDisk)
	}

	if handled != 5 {
		t.Errorf("handled %d lines, want 5", handled)
	}
}

func TestFollowFileAfterRotation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		w, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []string
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(line string, _ positions.Position) error {
				got = append(got, line)
				return nil
			})
		}()

		_, err = w.WriteString("one\ntw")
		if err != nil {
			t.Errorf("unable to write follow line: %q", err)
		}
		time.Sleep(time.Second)

		if err := os.Rename(path, path+".old"); err != nil {
			t.Fatalf("renaming test file failed")
		}
		_, err = w.WriteString("o\n\nthree\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(time.Second)

		w2, err := os.Create(path)
		if err != nil {
			t.Fatalf("creating new file failed")
		}

		_, err = w2.WriteString("four\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(time.Second)

		cancel()

		if err := <-done; err != nil {
			t.Errorf("Follow returned an error: %v", err)
		}

		want := []string{"one", "two", "", "three", "four"}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestFollowFileReadsLateLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		w, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []string
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(line string, _ positions.Position) error {
				got = append(got, line)
				return nil
			})
		}()

		_, err = w.WriteString("one\ntw")
		if err != nil {
			t.Errorf("unable to write follow line: %q", err)
		}
		time.Sleep(1010 * time.Millisecond)

		if err := os.Rename(path, path+".old"); err != nil {
			t.Fatalf("renaming test file failed")
		}
		_, err = w.WriteString("o\n\nthree\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(250 * time.Millisecond)

		w2, err := os.Create(path)
		if err != nil {
			t.Fatalf("creating new file failed")
		}
		defer func() { _ = w2.Close() }()

		_, err = w2.WriteString("four\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(time.Second)

		cancel()

		if err := <-done; err != nil {
			t.Errorf("Follow returned an error: %v", err)
		}

		want := []string{"one", "two", "", "three", "four"}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestFollowFileAfterTruncate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		w, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []string
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(line string, _ positions.Position) error {
				got = append(got, line)
				return nil
			})
		}()

		_, err = w.WriteString("one\ntwo\nhalf")
		if err != nil {
			t.Errorf("unable to write follow line: %q", err)
		}
		time.Sleep(time.Second)

		if err := w.Truncate(0); err != nil {
			t.Fatalf("truncating file failed")
		}
		_, err = w.WriteString("new\n")
		if err != nil {
			t.Errorf("unable to write follow line")
		}
		time.Sleep(time.Second)
		cancel()

		if err := <-done; err != nil {
			t.Errorf("Follow returned an error: %v", err)
		}

		want := []string{"one", "two", "new"}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

// The file is empty when FollowFile opens it, like the log of a new container.
// So the first bytes must be read again when the first lines arrive.
func TestFollowFileReportsPositions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		w, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = w.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []positions.Position
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, positions.Position{}, func(_ string, pos positions.Position) error {
				got = append(got, pos)
				return nil
			})
		}()

		time.Sleep(time.Second) // FollowFile has opened the empty file by now
		if _, err := w.WriteString("one\ntwo\n"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("FollowFile returned an error: %v", err)
		}

		if len(got) != 2 {
			t.Fatalf("got %d positions, want 2", len(got))
		}
		inode := savedAt(t, path, 0).Inode
		for i, wantOffset := range []int64{4, 8} {
			want := positions.Position{Inode: inode, Head: []byte("one\ntwo\n"), Offset: wantOffset}
			if !reflect.DeepEqual(got[i], want) {
				t.Errorf("line %d: got %+v, want %+v", i+1, got[i], want)
			}
		}
	})
}

// writeManyLines creates a log file with n lines and returns its path.
func writeManyLines(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "0.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("line\n", n)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A restart: the saved position says the first line was already sent.
func TestFollowFileResumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)

		lines, offsets := followAWhile(t, discard, path, start, nil)

		checkLines(t, lines, offsets, []string{"two"}, []int64{8})
	})
}

// The file was rotated while tailferry was stopped, and the rotated file is
// gone too. Its last line is lost; the new file must be read from the start.
func TestFollowFileIgnoresPositionOfGoneFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotate(t, path, "alpha\nbeta\n")
		if err := os.Remove(path + ".old"); err != nil {
			t.Fatal(err)
		}

		lines, offsets := followAWhile(t, discard, path, start, nil)

		checkLines(t, lines, offsets, []string{"alpha", "beta"}, []int64{6, 11})
	})
}

// The saved position is used for the first file only. The file after a
// rotation is new, so it is read from the start.
func TestFollowFileResumesThenRotates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)

		lines, offsets := followAWhile(t, discard, path, start, func() {
			rotate(t, path, "alpha\nbeta\n")
		})

		checkLines(t, lines, offsets, []string{"two", "alpha", "beta"}, []int64{8, 6, 11})
	})
}

// A saved offset past the end can't be right for this file, so it is read
// from the start instead.
func TestFollowFileIgnoresOffsetPastEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "short\n")
		start := savedAt(t, path, 100)

		lines, offsets := followAWhile(t, discard, path, start, nil)

		checkLines(t, lines, offsets, []string{"short"}, []int64{6})
	})
}

// The messages a person running tailferry needs: catching up on a file that
// was rotated while stopped, which file is read from where, and moving on
// after a rotation.
func TestFollowFileLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotate(t, path, "alpha\n") // rotated while stopped: start is in 0.log.old

		var logs bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		followAWhile(t, logger, path, start, func() {
			rotate(t, path, "beta\n")
		})

		for _, want := range []string{
			`level=INFO msg="catching up on rotated file" path=` + path + ` file=` + path + `.old`,
			`level=INFO msg="reading file" path=` + path,
			`level=INFO msg="finished the rotated file, moving to the new one" path=` + path,
		} {
			if !strings.Contains(logs.String(), want) {
				t.Errorf("logs don't contain %q\nlogs:\n%s", want, logs.String())
			}
		}
		if n := strings.Count(logs.String(), `msg="reading file"`); n != 2 {
			t.Errorf(`got %d "reading file" messages, want 2 (one per file)`, n)
		}
	})
}

// followAWhile follows path from start for two (fake) seconds. Halfway, it
// calls during, if given. It returns each line with the offset FollowFile
// reported for it. Call it inside synctest.Test.
func followAWhile(t *testing.T, logger *slog.Logger, path string, start positions.Position, during func()) ([]string, []int64) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var lines []string
	var offsets []int64
	done := make(chan error, 1)
	go func() {
		done <- FollowFile(ctx, logger, path, 250*time.Millisecond, start, func(line string, pos positions.Position) error {
			lines = append(lines, line)
			offsets = append(offsets, pos.Offset)
			return nil
		})
	}()

	time.Sleep(time.Second)
	if during != nil {
		during()
	}
	time.Sleep(time.Second)

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("FollowFile returned an error: %v", err)
	}
	return lines, offsets
}

// savedAt returns the position tailferry would have saved for path after
// sending offset bytes.
func savedAt(t *testing.T, path string, offset int64) positions.Position {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	pos, err := positions.At(f, offset)
	if err != nil {
		t.Fatal(err)
	}
	return pos
}

// rotate moves path aside and writes a new file with text in its place,
// the way the kubelet rotates a container log.
func rotate(t *testing.T, path, text string) {
	t.Helper()
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, text)
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkLines(t *testing.T, lines []string, offsets []int64, wantLines []string, wantOffsets []int64) {
	t.Helper()
	if !slices.Equal(lines, wantLines) {
		t.Errorf("lines: got %q, want %q", lines, wantLines)
	}
	if !slices.Equal(offsets, wantOffsets) {
		t.Errorf("offsets: got %v, want %v", offsets, wantOffsets)
	}
}
