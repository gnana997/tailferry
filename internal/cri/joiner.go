// Package cri parses log lines in the format that Kubernetes
// container runtimes write to disk.
package cri

import "slices"

// Joiner puts split log lines back together.
// It keeps unfinished text separately for each stream.
type Joiner struct {
	streamTable map[string]LogLine
}

// NewJoiner returns an empty Joiner, ready to use.
func NewJoiner() *Joiner {
	return &Joiner{streamTable: make(map[string]LogLine)}
}

// Add takes the next parsed line. It returns the complete line and true,
// or false if more pieces are still to come.
func (j *Joiner) Add(logLine LogLine) (LogLine, bool) {

	val, ok := j.streamTable[logLine.Stream]
	if ok {
		j.streamTable[logLine.Stream] = LogLine{
			Time:   val.Time,
			Stream: logLine.Stream,
			Flag:   logLine.Flag,
			Text:   val.Text + logLine.Text,
		}
	} else {
		j.streamTable[logLine.Stream] = logLine
	}

	if logLine.Flag == 'F' {
		logLine = j.streamTable[logLine.Stream]
		delete(j.streamTable, logLine.Stream)
		return logLine, true
	}

	return LogLine{}, false
}

// Flush returns the lines that never got their last piece, oldest first,
// and empties the Joiner.
func (j *Joiner) Flush() []LogLine {

	var left []LogLine

	for _, line := range j.streamTable {
		left = append(left, line)
	}
	clear(j.streamTable)

	slices.SortFunc(left, func(a LogLine, b LogLine) int {
		return a.Time.Compare(b.Time)
	})

	return left
}
