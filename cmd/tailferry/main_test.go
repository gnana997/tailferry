package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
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
