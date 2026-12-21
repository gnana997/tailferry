package tail

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestLineReaderKeepsHalfLines(t *testing.T) {
	var file bytes.Buffer
	lr := NewLineReader(&file, 0)

	steps := []struct {
		write   string
		want    string
		wantErr error
	}{
		{write: "one\ntw", want: "one"},
		{write: "", want: "", wantErr: io.EOF},
		{write: "o\n", want: "two"},
		{write: "three\n", want: "three"},
	}

	for i, step := range steps {
		file.WriteString(step.write)
		got, err := lr.Next()

		if got != step.want {
			t.Errorf("step-%d: got: %s, want: %s\n", i, got, step.want)
		}

		if !errors.Is(err, step.wantErr) {
			t.Errorf("step-%d: got: %v, want: %v\n", i, err, step.wantErr)
		}
	}
}

func TestLineReaderReadsManyLines(t *testing.T) {
	var file bytes.Buffer
	lr := NewLineReader(&file, 0)

	file.WriteString("a\nb\nc\n")
	for _, want := range []string{"a", "b", "c"} {
		got, err := lr.Next()
		if err != nil || got != want {
			t.Errorf("got %q, %v, want %q, nil", got, err, want)
		}
	}

	_, err := lr.Next()
	if !errors.Is(err, io.EOF) {
		t.Errorf("step-3: got: %v, want: %v\n", err, io.EOF)
	}
}

func TestLineReaderOffset(t *testing.T) {
	var file bytes.Buffer
	lr := NewLineReader(&file, 0)

	steps := []struct {
		write      string
		want       string
		wantOffset int64
		wantErr    error
	}{
		{write: "one\ntw", want: "one", wantOffset: 4},
		{write: "", want: "", wantOffset: 4, wantErr: io.EOF},
		{write: "o\n", want: "two", wantOffset: 8},
		{write: "\n", want: "", wantOffset: 9},
	}

	for i, step := range steps {
		file.WriteString(step.write)
		got, err := lr.Next()

		if got != step.want {
			t.Errorf("Text step-%d: got: %q, want: %q\n", i, got, step.want)
		}

		if !errors.Is(err, step.wantErr) {
			t.Errorf("Error step-%d: got: %v, want: %v\n", i, err, step.wantErr)
		}

		if lr.Offset() != step.wantOffset {
			t.Errorf("Offset step-%d: got: %v, want:%v\n", i, lr.Offset(), step.wantOffset)
		}
	}
}

// After a restart the reader starts in the middle of the file, so Offset
// counts from there and not from 0.
func TestLineReaderStartsCountingAtOffset(t *testing.T) {
	var file bytes.Buffer
	lr := NewLineReader(&file, 100)

	if got := lr.Offset(); got != 100 {
		t.Errorf("before reading: got offset %d, want 100", got)
	}

	file.WriteString("hi\n")
	line, err := lr.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if line != "hi" {
		t.Errorf("got line %q, want %q", line, "hi")
	}
	if got := lr.Offset(); got != 103 {
		t.Errorf("after one line: got offset %d, want 103", got)
	}
}
