package cri

import (
	"bytes"
	"io"
	"testing"
)

// FuzzParse checks what must be true for every line that Parse accepts.
func FuzzParse(f *testing.F) {
	f.Add([]byte("2026-12-18T21:19:26.1Z stdout F hello"))
	f.Add([]byte("2026-12-18T21:19:26.1Z stderr P     at handler"))
	f.Add([]byte("hello"))

	f.Fuzz(func(t *testing.T, line []byte) {
		got, err := Parse(line)
		if err != nil {
			return // refusing a bad line is correct
		}

		if got.Stream != "stdout" && got.Stream != "stderr" {
			t.Errorf("Stream: got %q, want stdout or stderr", got.Stream)
		}
		if got.Flag != 'F' && got.Flag != 'P' {
			t.Errorf("Flag: got %q, want F or P", got.Flag)
		}
		if !bytes.HasSuffix(line, []byte(got.Text)) {
			t.Errorf("Text: got %q, which is not the end of the line", got.Text)
		}
	})
}

// FuzzProcessLog checks that no file content, however broken, stops the reader.
func FuzzProcessLog(f *testing.F) {
	f.Add([]byte("2026-12-18T21:19:26.1Z stdout P hel\n2026-12-18T21:19:26.2Z stdout F lo\n"))
	f.Add([]byte("broken\n2026-12-18T21:19:26.1Z stderr F oops"))

	f.Fuzz(func(t *testing.T, data []byte) {
		skippedLines, err := ProcessLog(bytes.NewReader(data), io.Discard, 64)
		if err != nil {
			t.Errorf("ProcessLog returned an error: %v", err)
		}
		skipped := 0
		for _, count := range skippedLines {
			skipped += count
		}
		if lines := bytes.Count(data, []byte("\n")) + 1; skipped > lines {
			t.Errorf("skipped %d lines, but there are only %d", skipped, lines)
		}
	})
}
