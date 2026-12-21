package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gnana997/tailferry/internal/positions"
)

func TestVersion(t *testing.T) {
	var buf bytes.Buffer
	err := run(context.Background(), []string{"-version"}, &buf, io.Discard)
	if err != nil {
		t.Fatalf("parse error: %+v\n", err)
	}

	got := buf.String()
	want := "dev\n"

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHelpFlag(t *testing.T) {
	var buf bytes.Buffer

	err := run(context.Background(), []string{"-help"}, &buf, io.Discard)
	if err != nil {
		t.Fatalf("run returned an error: %v", err)
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestUnknownFlag(t *testing.T) {
	var buf bytes.Buffer

	err := run(context.Background(), []string{"-nope"}, &buf, io.Discard)

	if err == nil {
		t.Fatalf("this should have failed")
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestFileMissing(t *testing.T) {
	var buf bytes.Buffer

	err := run(context.Background(), []string{"-file", "no-file.log"}, &buf, io.Discard)

	if err == nil {
		t.Fatalf("this should have failed: %v", err)
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestNoFile(t *testing.T) {
	var buf bytes.Buffer

	err := run(context.Background(), []string{}, &buf, io.Discard)
	if err == nil {
		t.Fatal("expected an error when no file is given, got nil")
	}

	if !strings.Contains(err.Error(), "--file") {
		t.Errorf("error should mention --file, got %q", err)
	}
}

func TestFile(t *testing.T) {
	var out, errOut bytes.Buffer

	content := "2026-12-19T15:26:28.932082613Z stdout F shop starting on port 8080\n" +
		"this line is broken\n"
	path := filepath.Join(t.TempDir(), "a.log")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run(context.Background(), []string{"-file", path}, &out, &errOut); err != nil {
		t.Fatalf("run returned an error: %v", err)
	}

	wantOut := "2026-12-19T15:26:28.932082613Z stdout shop starting on port 8080\n"
	if out.String() != wantOut {
		t.Errorf("out: got %q, want %q", out.String(), wantOut)
	}

	wantErrOut := "Skipped Lines: 1\n\tunknown_time_format: 1\n"
	if errOut.String() != wantErrOut {
		t.Errorf("errOut: got %q, want %q", errOut.String(), wantErrOut)
	}
}

// This test needs two things to happen at the same time: run follows the file,
// while the test writes to it. So run gets its own goroutine.
func TestFollowReadsNewLines(t *testing.T) {
	// Inside synctest.Test the clock is fake, so the sleeps take no real time.
	synctest.Test(t, func(t *testing.T) {
		// 1. Prepare: an empty log file. The test plays the app and writes to it.
		path := filepath.Join(t.TempDir(), "a.log")
		app, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = app.Close() }()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		// 2. Start run in the background. It sends its result to done when it ends.
		var out, errOut bytes.Buffer
		done := make(chan error, 1)
		go func() {
			done <- run(ctx, []string{"-file", path, "-follow"}, &out, &errOut)
		}()

		// 3. Act: write, then sleep, so that run has time to read it.
		writeLog(t, app, "2026-12-20T10:00:00.1Z stdout F one\n")
		time.Sleep(time.Second)
		writeLog(t, app, "2026-12-20T10:00:01.1Z stdout F two\n"+
			"this line is broken\n"+
			"2026-12-20T10:00:02.1Z stdout P last words\n")
		time.Sleep(time.Second)

		// 4. Stop: cancel does what Ctrl-C does, and <-done waits until run has
		// really ended. Before that, run may still be writing to out and errOut.
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("run returned an error: %v", err)
		}

		// 5. Check. "last words" never got its last piece, so only Close writes it.
		wantOut := "2026-12-20T10:00:00.1Z stdout one\n" +
			"2026-12-20T10:00:01.1Z stdout two\n" +
			"2026-12-20T10:00:02.1Z stdout last words\n"
		if out.String() != wantOut {
			t.Errorf("out: got %q, want %q", out.String(), wantOut)
		}

		wantErrOut := "Skipped Lines: 1\n\tunknown_time_format: 1\n"
		if errOut.String() != wantErrOut {
			t.Errorf("errOut: got %q, want %q", errOut.String(), wantErrOut)
		}
	})
}

// writeLog writes text to the log file, and stops the test if that fails.
func writeLog(t *testing.T, w io.Writer, text string) {
	t.Helper()
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
}

// On stop, the positions file says how far the log was read.
func TestFollowSavesPositionsOnStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.log")
		posPath := filepath.Join(dir, "positions.json")
		app := createLog(t, path)

		r := startRun(t, "-file", path, "-follow", "-positions", posPath)
		writeLog(t, app, "2026-12-20T10:00:00.1Z stdout F one\n")
		time.Sleep(time.Second)
		r.stop(t)

		checkSavedOffset(t, posPath, path, fileSize(t, path))
	})
}

// While running, it saves every 5 seconds, but only when no half message is
// waiting. Otherwise a crash would lose the half that was never written.
func TestFollowSavesOnlyWhenIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.log")
		posPath := filepath.Join(dir, "positions.json")
		app := createLog(t, path)

		r := startRun(t, "-file", path, "-follow", "-positions", posPath)
		writeLog(t, app, "2026-12-20T10:00:00.1Z stdout F one\n")
		time.Sleep(6 * time.Second)

		// 6 seconds have passed, but this message isn't finished, so no save.
		writeLog(t, app, "2026-12-20T10:00:01.1Z stdout P half\n")
		time.Sleep(time.Second)
		if _, err := os.Stat(posPath); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("positions saved while a half message was waiting (stat: %v)", err)
		}

		// Now the message is complete, so it saves without waiting for stop.
		writeLog(t, app, "2026-12-20T10:00:01.1Z stdout F done\n")
		time.Sleep(time.Second)
		checkSavedOffset(t, posPath, path, fileSize(t, path))

		r.stop(t)
	})
}

// A restart continues where the last run stopped, so no line is sent twice.
func TestFollowContinuesAfterRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.log")
		posPath := filepath.Join(dir, "positions.json")
		app := createLog(t, path)

		first := startRun(t, "-file", path, "-follow", "-positions", posPath)
		writeLog(t, app, "2026-12-20T10:00:00.1Z stdout F one\n")
		time.Sleep(time.Second)
		first.stop(t)

		// The app keeps writing while tailferry is stopped.
		writeLog(t, app, "2026-12-20T10:00:01.1Z stdout F two\n")

		second := startRun(t, "-file", path, "-follow", "-positions", posPath)
		writeLog(t, app, "2026-12-20T10:00:02.1Z stdout F three\n")
		time.Sleep(time.Second)
		second.stop(t)

		if got, want := first.out.String(), "2026-12-20T10:00:00.1Z stdout one\n"; got != want {
			t.Errorf("first run: got %q, want %q", got, want)
		}
		want := "2026-12-20T10:00:01.1Z stdout two\n" +
			"2026-12-20T10:00:02.1Z stdout three\n"
		if got := second.out.String(); got != want {
			t.Errorf("second run: got %q, want %q", got, want)
		}
	})
}

// A broken positions file is reported and ignored: sending lines twice is
// better than not sending them at all.
func TestFollowIgnoresBrokenPositions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.log")
		posPath := filepath.Join(dir, "positions.json")
		app := createLog(t, path)
		writeLog(t, app, "2026-12-20T10:00:00.1Z stdout F one\n")
		if err := os.WriteFile(posPath, []byte("not json"), 0o600); err != nil {
			t.Fatal(err)
		}

		r := startRun(t, "-file", path, "-follow", "-positions", posPath)
		time.Sleep(time.Second)
		r.stop(t)

		if got, want := r.out.String(), "2026-12-20T10:00:00.1Z stdout one\n"; got != want {
			t.Errorf("out: got %q, want %q", got, want)
		}
		if !strings.Contains(r.errOut.String(), "ignoring "+posPath) {
			t.Errorf("errOut: got %q, want a warning about %s", r.errOut.String(), posPath)
		}
		checkSavedOffset(t, posPath, path, fileSize(t, path))
	})
}

func TestPositionsNeedsFollow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	err := run(context.Background(), []string{"-file", path, "-positions", path + ".pos"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("got no error, want one about --follow")
	}
}

// running is a run started in the background by startRun.
type running struct {
	cancel      context.CancelFunc
	done        chan error
	out, errOut bytes.Buffer
}

// startRun starts run with args in its own goroutine, like TestFollowReadsNewLines
// does. Call stop before reading out or errOut.
func startRun(t *testing.T, args ...string) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r := &running{cancel: cancel, done: make(chan error, 1)}
	go func() {
		r.done <- run(ctx, args, &r.out, &r.errOut)
	}()
	return r
}

// stop does what Ctrl-C does and waits until run has ended.
func (r *running) stop(t *testing.T) {
	t.Helper()
	r.cancel()
	if err := <-r.done; err != nil {
		t.Fatalf("run returned an error: %v", err)
	}
}

// createLog creates an empty log file that the test can append to.
func createLog(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// checkSavedOffset loads the positions file and checks the offset for logPath.
func checkSavedOffset(t *testing.T, posPath, logPath string, want int64) {
	t.Helper()
	saved, err := positions.Load(posPath)
	if err != nil {
		t.Fatal(err)
	}
	pos, ok := saved[logPath]
	if !ok {
		t.Fatalf("no position saved for %s (saved: %v)", logPath, saved)
	}
	if pos.Offset != want {
		t.Errorf("saved offset: got %d, want %d", pos.Offset, want)
	}
}
