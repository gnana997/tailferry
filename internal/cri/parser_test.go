package cri

import (
	"errors"
	"testing"
	"time"
)

// Lines that Parse must accept, and what it must find in them.
func TestParse(t *testing.T) {
	wantTime := time.Date(2026, 12, 18, 21, 19, 26, 512345678, time.UTC)

	tests := []struct {
		name   string
		line   string
		stream string
		flag   rune
		text   string
	}{
		{
			name:   "full line from stdout",
			line:   "2026-12-18T21:19:26.512345678Z stdout F hello world",
			stream: "stdout",
			flag:   'F',
			text:   "hello world",
		},
		{
			name:   "partial line",
			line:   "2026-12-18T21:19:26.512345678Z stdout P first half",
			stream: "stdout",
			flag:   'P',
			text:   "first half",
		},
		{
			name:   "indentation is kept",
			line:   "2026-12-18T21:19:26.512345678Z stderr F     at handler (app.js:10)",
			stream: "stderr",
			flag:   'F',
			text:   "    at handler (app.js:10)",
		},
		{
			name:   "spaces at the end are kept",
			line:   "2026-12-18T21:19:26.512345678Z stdout F hello  ",
			stream: "stdout",
			flag:   'F',
			text:   "hello  ",
		},
		{
			name:   "app printed an empty line",
			line:   "2026-12-18T21:19:26.512345678Z stdout F ",
			stream: "stdout",
			flag:   'F',
			text:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.line))
			if err != nil {
				t.Fatalf("Parse returned an error: %v", err)
			}
			if !got.Time.Equal(wantTime) {
				t.Errorf("Time: got %v, want %v", got.Time, wantTime)
			}
			if got.Stream != tt.stream {
				t.Errorf("Stream: got %q, want %q", got.Stream, tt.stream)
			}
			if got.Flag != tt.flag {
				t.Errorf("Flag: got %q, want %q", got.Flag, tt.flag)
			}
			if got.Text != tt.text {
				t.Errorf("Text: got %q, want %q", got.Text, tt.text)
			}
		})
	}
}

// Lines that Parse must refuse with an error. It must never panic.
func TestParseRejects(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		reason Reason
	}{
		{name: "empty line", line: "", reason: ReasonLogFormat},
		{name: "one word", line: "hello", reason: ReasonLogFormat},
		{name: "time is not a time", line: "yesterday stdout F hi", reason: ReasonTime},
		{name: "nothing after the time", line: "2026-12-18T21:19:26Z", reason: ReasonLogFormat},
		{name: "nothing after the stream", line: "2026-12-18T21:19:26Z stdout", reason: ReasonFlag},
		{name: "flag is too long", line: "2026-12-18T21:19:26Z stdout FP hi", reason: ReasonFlag},
		{name: "unknown stream", line: "2026-12-18T21:19:26Z banana F hi", reason: ReasonStream},
		{name: "unknown flag", line: "2026-12-18T21:19:26Z stdout X hi", reason: ReasonFlag},
		{name: "two spaces before the stream", line: "2026-12-18T21:19:26Z  stdout F hi", reason: ReasonStream},
		{name: "two spaces before the flag", line: "2026-12-18T21:19:26Z stdout  F hi", reason: ReasonFlag},
		{name: "flag is missing", line: "2026-12-18T21:19:26Z stdout   hi", reason: ReasonFlag},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Turns a panic into a normal failure, so the other tests still run.
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panicked: %v", tt.line, r)
				}
			}()

			_, err := Parse([]byte(tt.line))

			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Fatalf("Parse(%q): got error %v, want a *ParseError", tt.line, err)
			}
			if parseErr.Reason != tt.reason {
				t.Errorf("Parse(%q): got reason %q, want %q", tt.line, parseErr.Reason, tt.reason)
			}
		})
	}
}
