// Package cri parses log lines in the format that Kubernetes
// container runtimes write to disk.
package cri

// Joiner puts split log lines back together.
// It keeps unfinished text separately for each stream.
type Joiner struct {
	streamTable map[string]string
}

// NewJoiner returns an empty Joiner, ready to use.
func NewJoiner() *Joiner {
	return &Joiner{streamTable: make(map[string]string)}
}

// Add takes the next parsed line. It returns the complete line and true,
// or false if more pieces are still to come.
func (j *Joiner) Add(logLine LogLine) (LogLine, bool) {

	j.streamTable[logLine.Stream] += logLine.Text
	val := j.streamTable[logLine.Stream]

	if logLine.Flag == 'F' {
		logLine.Text = val
		delete(j.streamTable, logLine.Stream)
		return logLine, true
	}

	return LogLine{}, false
}
