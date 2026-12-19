package cri

import (
	"testing"
	"time"
)

// joinerStep is one call to Add, and what it should return.
type joinerStep struct {
	in       LogLine
	wantText string
	wantDone bool
}

// runJoinerSteps sends all the steps, in order, to the same Joiner.
func runJoinerSteps(t *testing.T, steps []joinerStep) {
	t.Helper() // failures point at the test that called this, not at this function

	j := NewJoiner()
	for i, step := range steps {
		got, done := j.Add(step.in)
		if done != step.wantDone || got.Text != step.wantText {
			t.Errorf("step %d: got %q, %v, want %q, %v", i, got.Text, done, step.wantText, step.wantDone)
		}
	}
}

// A line on stderr must not get mixed into an unfinished line on stdout.
func TestJoinerKeepsStreamsApart(t *testing.T) {
	start := time.Date(2026, 12, 18, 21, 19, 26, 0, time.UTC)

	runJoinerSteps(t, []joinerStep{
		{
			in:       LogLine{Time: start, Stream: "stdout", Flag: 'P', Text: "hel"},
			wantText: "",
			wantDone: false,
		},
		{
			in:       LogLine{Time: start.Add(1 * time.Millisecond), Stream: "stderr", Flag: 'F', Text: "oops"},
			wantText: "oops",
			wantDone: true,
		},
		{
			in:       LogLine{Time: start.Add(2 * time.Millisecond), Stream: "stdout", Flag: 'F', Text: "lo"},
			wantText: "hello",
			wantDone: true,
		},
	})
}

// After a joined line is sent, the next line must not contain its text.
func TestJoinerStartsFresh(t *testing.T) {
	start := time.Date(2026, 12, 18, 21, 19, 26, 0, time.UTC)

	runJoinerSteps(t, []joinerStep{
		{
			in:       LogLine{Time: start, Stream: "stdout", Flag: 'P', Text: "hel"},
			wantText: "",
			wantDone: false,
		},
		{
			in:       LogLine{Time: start.Add(1 * time.Millisecond), Stream: "stdout", Flag: 'F', Text: "lo"},
			wantText: "hello",
			wantDone: true,
		},
		{
			in:       LogLine{Time: start.Add(2 * time.Millisecond), Stream: "stdout", Flag: 'F', Text: "new"},
			wantText: "new",
			wantDone: true,
		},
	})
}

func TestJoinerJoinsManyPieces(t *testing.T) {
	start := time.Date(2026, 12, 18, 21, 19, 26, 0, time.UTC)

	runJoinerSteps(t, []joinerStep{
		{
			in:       LogLine{Time: start, Stream: "stdout", Flag: 'P', Text: "a"},
			wantText: "",
			wantDone: false,
		},
		{
			in:       LogLine{Time: start.Add(1 * time.Millisecond), Stream: "stdout", Flag: 'P', Text: "b"},
			wantText: "",
			wantDone: false,
		},
		{
			in:       LogLine{Time: start.Add(2 * time.Millisecond), Stream: "stdout", Flag: 'F', Text: "c"},
			wantText: "abc",
			wantDone: true,
		},
	})
}

func TestJoinerKeepsFirstTime(t *testing.T) {
	start := time.Date(2026, 12, 18, 21, 19, 26, 0, time.UTC)

	j := NewJoiner()
	j.Add(LogLine{Time: start, Stream: "stdout", Flag: 'P', Text: "hel"})
	got, done := j.Add(LogLine{Time: start.Add(time.Second), Stream: "stdout", Flag: 'F', Text: "lo"})

	if !done {
		t.Fatalf("Done: got %v, want true", done)
	}

	if !got.Time.Equal(start) {
		t.Errorf("Time: got %v, want %v", got.Time, start)
	}

	if got.Flag != 'F' {
		t.Errorf("Flag: got %c, want %c", got.Flag, 'F')
	}
}

func TestFlushReturnsLeftovers(t *testing.T) {
	start := time.Date(2026, 12, 18, 21, 19, 26, 0, time.UTC)

	j := NewJoiner()
	j.Add(LogLine{Time: start, Stream: "stdout", Flag: 'P', Text: "a"})
	j.Add(LogLine{Time: start.Add(1 * time.Second), Stream: "stderr", Flag: 'P', Text: "x"})
	j.Add(LogLine{Time: start.Add(2 * time.Second), Stream: "stdout", Flag: 'P', Text: "b"})

	got := j.Flush()
	if len(got) != 2 {
		t.Fatalf("got %d lines, want 2: %+v", len(got), got)
	}
	// check got[0].Text and got[1].Text

	if got[0].Text != "ab" {
		t.Errorf("1st Log: got %s, want %s", got[0].Text, "ab")
	}

	if got[1].Text != "x" {
		t.Errorf("2nd Log: got %s, want %s", got[1].Text, "x")
	}
}

func TestFlushEmpties(t *testing.T) {
	j := NewJoiner()
	j.Add(LogLine{Stream: "stdout", Flag: 'P', Text: "a"})

	first := j.Flush()
	second := j.Flush()

	// first must have 1 line
	if len(first) != 1 {
		t.Fatalf("first must have 1 line but got %v", len(first))
	}

	// second must have 0 lines
	if len(second) != 0 {
		t.Fatalf("second must have 0 lines but got %v", len(second))
	}
}
