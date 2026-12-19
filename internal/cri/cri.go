// Package cri parses log lines in the format that Kubernetes
// container runtimes write to disk.
package cri

import (
	"bytes"
	"fmt"
	"time"
)

// LogLine is one parsed line from a container log file.
type LogLine struct {
	Time   time.Time // when the runtime received the line
	Stream string    // "stdout" or "stderr"
	Flag   rune      // 'F' for full or last piece, 'P' for partial
	Text   string    // what the app printed, spaces included
}

// Parse splits one log line into its parts. The line must not end
// with a newline. It returns an error if any part is missing or invalid.
func Parse(line []byte) (LogLine, error) {
	var logLine LogLine

	timeBytes, after, found := bytes.Cut(line, []byte(" "))
	if !found {
		return logLine, fmt.Errorf("wrong line format")
	}

	t, err := time.Parse(time.RFC3339Nano, string(timeBytes))
	if err != nil {
		return logLine, fmt.Errorf("parse time error: %w", err)
	}
	logLine.Time = t

	streamBytes, after, _ := bytes.Cut(after, []byte(" "))
	if !bytes.Equal(streamBytes, []byte("stdout")) && !bytes.Equal(streamBytes, []byte("stderr")) {
		return logLine, fmt.Errorf("unknown stream %q", streamBytes)
	}
	logLine.Stream = string(streamBytes)

	flagBytes, after, _ := bytes.Cut(after, []byte(" "))
	if !bytes.Equal(flagBytes, []byte("F")) && !bytes.Equal(flagBytes, []byte("P")) {
		return logLine, fmt.Errorf("unknown flag %q", flagBytes)
	}
	logLine.Flag = rune(flagBytes[0])

	logLine.Text = string(after)

	return logLine, nil
}
