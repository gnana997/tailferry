package cri

import (
	"bytes"
	"io"
	"maps"
	"testing"
)

const testTime = "2026-12-21T10:00:00Z "

// The steps run in order on one Processor, because Idle depends on the lines
// before it.
func TestProcessorIdle(t *testing.T) {
	p := NewProcessor(io.Discard, 1024)
	if !p.Idle() {
		t.Fatal("a new Processor: Idle is false, want true")
	}

	steps := []struct {
		line     string
		wantIdle bool
	}{
		{testTime + "stdout P hel", false},
		// stderr is complete, but stdout is still waiting for its last piece.
		{testTime + "stderr F err", false},
		{testTime + "stdout F lo", true},
		// An invalid line is skipped, so it can't leave anything waiting.
		{"not a CRI line", true},
	}
	for _, step := range steps {
		if err := p.HandleLine(step.line); err != nil {
			t.Fatalf("%q: HandleLine returned an error: %v", step.line, err)
		}
		if got := p.Idle(); got != step.wantIdle {
			t.Errorf("after %q: Idle is %v, want %v", step.line, got, step.wantIdle)
		}
	}
}

func TestProcessorCountsInvalidLines(t *testing.T) {
	var out bytes.Buffer
	p := NewProcessor(&out, 1024)
	lines := []string{
		testTime + "stdout F good",
		testTime + "stdin F wrong stream",
		testTime + "stdout X wrong flag",
		testTime + "stderr X wrong flag again",
	}
	for _, line := range lines {
		if err := p.HandleLine(line); err != nil {
			t.Fatalf("%q: an invalid line must not be an error, got %v", line, err)
		}
	}

	want := map[Reason]int{ReasonStream: 1, ReasonFlag: 2}
	if got := p.Skipped(); !maps.Equal(got, want) {
		t.Errorf("Skipped: got %v, want %v", got, want)
	}
	if want := "2026-12-21T10:00:00Z stdout good\n"; out.String() != want {
		t.Errorf("out: got %q, want %q", out.String(), want)
	}
}

func TestProcessorCloseWritesLeftovers(t *testing.T) {
	var out bytes.Buffer
	p := NewProcessor(&out, 1024)
	if err := p.HandleLine(testTime + "stdout P last words"); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("before Close: got %q, want nothing yet", out.String())
	}

	if err := p.Close(); err != nil {
		t.Fatalf("Close returned an error: %v", err)
	}
	if want := "2026-12-21T10:00:00Z stdout last words\n"; out.String() != want {
		t.Errorf("after Close: got %q, want %q", out.String(), want)
	}
	if !p.Idle() {
		t.Error("after Close: Idle is false, want true")
	}
}
