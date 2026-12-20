package tail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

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
			done <- FollowFile(ctx, path, 250*time.Millisecond, func(line string) error {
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
	err := FollowFile(ctx, path, 250*time.Millisecond, func(string) error {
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
	err := FollowFile(ctx, path, 250*time.Millisecond, func(string) error {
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
			done <- FollowFile(ctx, path, 250*time.Millisecond, func(line string) error {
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
			done <- FollowFile(ctx, path, 250*time.Millisecond, func(line string) error {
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
			done <- FollowFile(ctx, path, 250*time.Millisecond, func(line string) error {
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

// writeManyLines creates a log file with n lines and returns its path.
func writeManyLines(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "0.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("line\n", n)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
