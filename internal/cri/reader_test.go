package cri

import (
	"bytes"
	"errors"
	"maps"
	"strings"
	"testing"
)

func TestProcessLog(t *testing.T) {
	input := `2026-12-18T21:19:26.1Z stdout F started
2026-12-18T21:19:26.2Z stdout P hel
this line is broken
2026-12-18T21:19:26.3Z stderr F oops
2026-12-18T21:19:26.4Z stdout F lo
2026-12-18T21:19:26.5Z stdout P no newline at the end`

	want := `2026-12-18T21:19:26.1Z stdout started
2026-12-18T21:19:26.3Z stderr oops
2026-12-18T21:19:26.2Z stdout hello
2026-12-18T21:19:26.5Z stdout no newline at the end
`

	var out bytes.Buffer
	skippedLines, err := ProcessLog(strings.NewReader(input), &out, 1024)

	// err must be nil
	if err != nil {
		t.Errorf("no errors should occur but got %v", err)
	}

	// skipped must be 1
	if !maps.Equal(skippedLines, map[Reason]int{ReasonTime: 1}) {
		t.Errorf("Skipped Lines: got %v, want %d", skippedLines, 1)
	}

	// out.String() must equal want
	if out.String() != want {
		t.Errorf("Out should match want %v", out.String())
	}
}

type brokenWriter struct{}

func (brokenWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("disk full")
}

func TestProcessLogReportsWriteError(t *testing.T) {
	input := `2026-12-18T21:19:26.1Z stdout F started`
	var out brokenWriter
	_, err := ProcessLog(strings.NewReader(input), &out, 1024)

	if err == nil {
		t.Errorf("It should throw error but got nil")
	}
}
