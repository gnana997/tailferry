package tail

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var got []string
		done := make(chan error, 1)
		go func() {
			done <- Follow(ctx, f, 250*time.Millisecond, func(line string) error {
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

type endless struct{}

func (endless) Read(p []byte) (int, error) { return copy(p, "line\n"), nil }

func TestFollowStopsWhileBusy(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var endlessFile endless
	handled := 0

	if err := Follow(ctx, endlessFile, 250*time.Millisecond, func(_ string) error {
		handled++
		if handled == 5 {
			cancel()
		}
		return nil
	}); err != nil {
		t.Errorf("Follow returned an error: %v", err)
	}

	if handled != 5 {
		t.Errorf("got %d, want %d", handled, 5)
	}
}

func TestFollowReturnsHandleError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var endlessFile endless
	handled := 0

	if err := Follow(ctx, endlessFile, 250*time.Millisecond, func(_ string) error {
		handled++
		if handled == 5 {
			return fmt.Errorf("follow failed test")
		}
		return nil
	}); err == nil {
		t.Errorf("Follow returned no error")
	}

	if handled != 5 {
		t.Errorf("got %d, want %d", handled, 5)
	}
}
