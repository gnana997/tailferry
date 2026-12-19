package cri

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ProcessLog reads CRI lines from r and writes the joined app lines to out.
// Invalid lines are skipped, and it returns how many were skipped for each
// reason. The error is only for problems with r or out, never for a bad line.
func ProcessLog(r io.Reader, out io.Writer, maxBytes int) (map[Reason]int, error) {
	br := bufio.NewReader(r)
	parseErrors := make(map[Reason]int)
	j := NewJoiner(maxBytes)

	for {
		// ReadString can return text and an error together, for example when the
		// last line has no newline. So use the text first, then check the error.
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			logLine, err := Parse([]byte(strings.TrimSuffix(line, "\n")))
			if err != nil {
				var parseErr *ParseError
				if errors.As(err, &parseErr) {
					parseErrors[parseErr.Reason]++
				}
			} else if l, done := j.Add(logLine); done {
				if err := writeLine(out, l); err != nil {
					return parseErrors, err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			// The file is finished, so the missing last pieces will never come.
			for _, line := range j.Flush() {
				if err := writeLine(out, line); err != nil {
					return parseErrors, err
				}
			}
			return parseErrors, nil
		}

		if err != nil {
			return parseErrors, fmt.Errorf("read line: %w", err)
		}
	}
}

// writeLine writes one app line with its time and stream.
func writeLine(out io.Writer, line LogLine) error {
	_, err := fmt.Fprintf(out, "%s %s %s\n", line.Time.Format(time.RFC3339Nano), line.Stream, line.Text)
	if err != nil {
		return err
	}
	return err
}
