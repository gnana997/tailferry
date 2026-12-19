package cri

import (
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
		name string
		line string
	}{
		{name: "empty line", line: ""},
		{name: "one word", line: "hello"},
		{name: "time is not a time", line: "yesterday stdout F hi"},
		{name: "nothing after the time", line: "2026-12-18T21:19:26Z"},
		{name: "nothing after the stream", line: "2026-12-18T21:19:26Z stdout"},
		{name: "flag is too long", line: "2026-12-18T21:19:26Z stdout FP hi"},
		{name: "unknown stream", line: "2026-12-18T21:19:26Z banana F hi"},
		{name: "unknown flag", line: "2026-12-18T21:19:26Z stdout X hi"},
		{name: "two spaces before the stream", line: "2026-12-18T21:19:26Z  stdout F hi"},
		{name: "two spaces before the flag", line: "2026-12-18T21:19:26Z stdout  F hi"},
		{name: "flag is missing", line: "2026-12-18T21:19:26Z stdout   hi"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Turns a panic into a normal failure, so the other tests still run.
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panicked: %v", tt.line, r)
				}
			}()

			if _, err := Parse([]byte(tt.line)); err == nil {
				t.Errorf("Parse(%q) returned no error, want one", tt.line)
			}
		})
	}
}
