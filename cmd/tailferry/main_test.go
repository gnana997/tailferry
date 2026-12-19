package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	var buf bytes.Buffer

	err := run([]string{"-version"}, &buf, io.Discard)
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

	err := run([]string{"-help"}, &buf, io.Discard)
	if err != nil {
		t.Fatalf("run returned an error: %v", err)
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestUnknownFlag(t *testing.T) {
	var buf bytes.Buffer

	err := run([]string{"-nope"}, &buf, io.Discard)

	if err == nil {
		t.Fatalf("this should have failed")
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestFileMissing(t *testing.T) {
	var buf bytes.Buffer

	err := run([]string{"-file", "no-file.log"}, &buf, io.Discard)

	if err == nil {
		t.Fatalf("this should have failed: %v", err)
	}

	if buf.Len() > 0 {
		t.Fatalf("this should have been empty")
	}
}

func TestNoFile(t *testing.T) {
	var buf bytes.Buffer

	err := run([]string{}, &buf, io.Discard)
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

	if err := run([]string{"-file", path}, &out, &errOut); err != nil {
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
