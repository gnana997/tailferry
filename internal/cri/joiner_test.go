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
