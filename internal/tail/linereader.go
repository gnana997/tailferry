// Package tail follows log files as they grow.
package tail

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// LineReader reads complete lines from a file that may still be growing.
// It remembers a half-written line until the rest arrives.
type LineReader struct {
	br          *bufio.Reader
	offset      int64
	pendingLine string
}

// NewLineReader returns a LineReader that reads from r from offset. offset
// is where r starts in the file, so Offset counts from there.
// The caller must already have moved r to offset.
func NewLineReader(r io.Reader, offset int64) *LineReader {
	return &LineReader{br: bufio.NewReader(r), pendingLine: "", offset: offset}
}

// Next returns the next complete line, without its newline.
//
// io.EOF means there is no complete line yet, not that the file is finished.
// Call Next again later, and it continues from the same place.
func (lr *LineReader) Next() (string, error) {
	line, err := lr.br.ReadString('\n')
	lr.pendingLine += strings.TrimSuffix(line, "\n")

	if errors.Is(err, io.EOF) {
		return "", io.EOF
	}

	if err != nil {
		return "", fmt.Errorf("read line: %w", err)
	}

	full := lr.pendingLine
	lr.offset += int64(len(full)) + 1
	lr.pendingLine = ""
	return full, nil
}

// Offset returns how many bytes belong to the lines that Next has returned.
// A half line isn't counted, so reading can start again from here.
func (lr *LineReader) Offset() int64 {
	return lr.offset
}
