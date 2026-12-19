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
// It returns how many lines it skipped because they were invalid.
func ProcessLog(r io.Reader, out io.Writer, maxBytes int) (int, error) {
	br := bufio.NewReader(r)
	parseErrors := 0

	j := NewJoiner(maxBytes)

	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			logLine, err := Parse([]byte(strings.TrimSuffix(line, "\n")))
			if err != nil {
				parseErrors++
			} else if l, done := j.Add(logLine); done {
				if err := writeLine(out, l); err != nil {
					return parseErrors, err
				}
			}
		}
		if errors.Is(err, io.EOF) {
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

func writeLine(out io.Writer, line LogLine) error {
	_, err := fmt.Fprintf(out, "%s %s %s\n", line.Time.Format(time.RFC3339Nano), line.Stream, line.Text)
	if err != nil {
		return err
	}
	return err
}
