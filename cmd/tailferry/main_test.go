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
	var buf bytes.Buffer
	var errOut bytes.Buffer

	path := filepath.Join(t.TempDir(), "a.log")
	if err := os.WriteFile(path, []byte("2026-12-19T15:26:28.932082613Z stdout F shop starting on port 8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := run([]string{"-file", path}, &buf, &errOut)

	if err != nil {
		t.Fatalf("should have no errors but got %v", err)
	}

	if buf.Len() == 0 {
		t.Fatalf("this should have a log but got 0")
	}

	if errOut.Len() != 0 {
		t.Fatalf("this should have 0 logs")
	}
}
