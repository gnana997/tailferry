package tail

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gnana997/tailferry/internal/positions"
)

// A container folder as the kubelet leaves it: the current file, rotated
// files with a time in their name, compressed ones, one being compressed, and
// the file of the container's next restart.
func TestRotatedFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "0.log")
	for _, name := range []string{
		"0.log",
		"0.log.20261221-100000",
		"0.log.20261220-100000.gz",
		"0.log.20261221-090000",
		"0.log.20261221-110000.tmp",
		"1.log",
	} {
		writeFile(t, filepath.Join(dir, name), "x\n")
	}

	got, err := rotatedFiles(path)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		filepath.Join(dir, "0.log.20261221-090000"),
		filepath.Join(dir, "0.log.20261221-100000"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// One rotation while stopped: the rest of the old file comes first, then the
// new file from its start.
func TestFollowFileCatchesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotateTo(t, path, "20261221-100000", "alpha\nbeta\n")

		lines, offsets := followAWhile(t, discard, path, start, nil)

		checkLines(t, lines, offsets, []string{"two", "alpha", "beta"}, []int64{8, 6, 11})
	})
}

// Several rotations while stopped, and none of the files was compressed
// (another rotation tool, or the kubelet failed to compress). Every file is
// read, oldest first. Files older than the saved one were already sent.
func TestFollowFileCatchesUpSeveralFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "old\n")
		rotateTo(t, path, "20261221-090000", "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotateTo(t, path, "20261221-100000", "a\n")
		rotateTo(t, path, "20261221-110000", "b\n")
		rotateTo(t, path, "20261221-120000", "c\n")

		lines, offsets := followAWhile(t, discard, path, start, nil)

		checkLines(t, lines, offsets, []string{"two", "a", "b", "c"}, []int64{8, 2, 2, 2})
	})
}

// The kubelet compressed the saved file. tailferry can't read it, so it warns
// that lines are lost and reads every rotated file that is left.
func TestFollowFileCatchesUpAfterCompressed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotateTo(t, path, "20261221-100000", "a\n")
		compress(t, path+".20261221-100000")
		rotateTo(t, path, "20261221-110000", "b\n")

		var logs bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		lines, offsets := followAWhile(t, logger, path, start, nil)

		// Only "two" is lost. The file with "a" is still there, and newer than
		// the lost one, so it wasn't sent yet.
		checkLines(t, lines, offsets, []string{"a", "b"}, []int64{2, 2})
		want := `level=WARN msg="the file of the saved position is gone, its unread lines are lost" path=` + path
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs don't contain %q\nlogs:\n%s", want, logs.String())
		}
	})
}

// The kubelet rotates again while tailferry is still catching up. The file
// that was 0.log is now a rotated file, newer than the one being read, and
// must not be skipped.
func TestFollowFileCatchesUpWhileRotating(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, "one\ntwo\n")
		start := savedAt(t, path, 4)
		rotateTo(t, path, "20261221-100000", "alpha\n")

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var lines []string
		done := make(chan error, 1)
		go func() {
			done <- FollowFile(ctx, discard, path, 250*time.Millisecond, start, func(line string, _ positions.Position) error {
				lines = append(lines, line)
				// handle runs in the middle of catchUp, so this is
				// "while catching up".
				if line == "two" {
					rotateTo(t, path, "20261221-110000", "beta\n")
				}
				return nil
			})
		}()
		time.Sleep(time.Second)
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("FollowFile returned an error: %v", err)
		}

		want := []string{"two", "alpha", "beta"}
		if !slices.Equal(lines, want) {
			t.Errorf("got %q, want %q", lines, want)
		}
	})
}

// Ctrl-C while catching up stops at once, without following path.
func TestFollowFileStopsWhileCatchingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "0.log")
		writeFile(t, path, strings.Repeat("line\n", 100))
		start := savedAt(t, path, 0)
		rotateTo(t, path, "20261221-100000", "new\n")

		// The timeout is only a safety net: if catching up is broken, the 5th
		// line never comes, nothing calls cancel, and FollowFile would wait
		// forever. Inside synctest the 10 seconds pass at once.
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		handled := 0
		err := FollowFile(ctx, discard, path, 250*time.Millisecond, start, func(_ string, _ positions.Position) error {
			handled++
			if handled == 5 {
				cancel()
			}
			return nil
		})
		if err != nil {
			t.Fatalf("FollowFile returned an error: %v", err)
		}
		if handled != 5 {
			t.Errorf("handled %d lines, want 5", handled)
		}
	})
}

// An error from handle while catching up stops FollowFile with that error.
func TestFollowFileReturnsHandleErrorWhileCatchingUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "0.log")
	writeFile(t, path, "one\ntwo\n")
	start := savedAt(t, path, 4)
	rotateTo(t, path, "20261221-100000", "alpha\n")

	errStop := errors.New("stop")
	var lines []string
	err := FollowFile(t.Context(), discard, path, 250*time.Millisecond, start, func(line string, _ positions.Position) error {
		lines = append(lines, line)
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Errorf("got error %v, want %v", err, errStop)
	}
	// Only the first line: the error stopped it inside the rotated file.
	if want := []string{"two"}; !slices.Equal(lines, want) {
		t.Errorf("handled %q, want %q", lines, want)
	}
}

// rotateTo renames path the way the kubelet does, to path.stamp, and writes a
// new file with text in its place.
func rotateTo(t *testing.T, path, stamp, text string) {
	t.Helper()
	if err := os.Rename(path, path+"."+stamp); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, text)
}

// compress replaces name with name.gz, as the kubelet does when the next
// rotation comes. The content doesn't matter: tailferry doesn't read .gz files.
func compress(t *testing.T, name string) {
	t.Helper()
	if err := os.Rename(name, name+".gz"); err != nil {
		t.Fatal(err)
	}
}
