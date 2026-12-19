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
// with a newline. If any part is missing or invalid, the error is a *ParseError.
func Parse(line []byte) (LogLine, error) {
	var logLine LogLine

	timeBytes, after, found := bytes.Cut(line, []byte(" "))
	if !found {
		return logLine, &ParseError{ReasonLogFormat, fmt.Errorf("no space after the time")}
	}

	t, err := time.Parse(time.RFC3339Nano, string(timeBytes))
	if err != nil {
		return logLine, &ParseError{ReasonTime, fmt.Errorf("unknown time format: %w", err)}
	}
	logLine.Time = t

	streamBytes, after, _ := bytes.Cut(after, []byte(" "))
	if !bytes.Equal(streamBytes, []byte("stdout")) && !bytes.Equal(streamBytes, []byte("stderr")) {
		return logLine, &ParseError{ReasonStream, fmt.Errorf("unknown stream %q", streamBytes)}
	}
	logLine.Stream = string(streamBytes)

	flagBytes, after, _ := bytes.Cut(after, []byte(" "))
	if !bytes.Equal(flagBytes, []byte("F")) && !bytes.Equal(flagBytes, []byte("P")) {
		return logLine, &ParseError{ReasonFlag, fmt.Errorf("unknown flag %q", flagBytes)}
	}
	logLine.Flag = rune(flagBytes[0])

	logLine.Text = string(after)

	return logLine, nil
}
