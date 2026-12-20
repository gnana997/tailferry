package cri

import (
	"errors"
	"io"
)

// Processor turns CRI lines into app lines, one line at a time.
// It remembers unfinished lines and counts the invalid ones.
type Processor struct {
	out         io.Writer
	parseErrors map[Reason]int
	j           *Joiner
}

// NewProcessor returns an initialised Processor, ready to use.
func NewProcessor(out io.Writer, maxBytes int) *Processor {
	return &Processor{
		out:         out,
		parseErrors: make(map[Reason]int),
		j:           NewJoiner(maxBytes),
	}
}

// HandleLine processes one line, without its newline. An invalid line is
// counted, and isn't an error. An error means the output couldn't be written.
func (p *Processor) HandleLine(line string) error {

	logLine, err := Parse([]byte(line))
	if err != nil {
		var parseErr *ParseError
		if errors.As(err, &parseErr) {
			p.parseErrors[parseErr.Reason]++
		}
	} else if l, done := p.j.Add(logLine); done {
		if err := writeLine(p.out, l); err != nil {
			return err
		}
	}

	return nil
}

// Skipped returns how many lines were invalid, for each reason.
func (p *Processor) Skipped() map[Reason]int {
	return p.parseErrors
}

// Close writes the lines that never got their last piece.
// Call it once, after the last line.
func (p *Processor) Close() error {
	for _, line := range p.j.Flush() {
		if err := writeLine(p.out, line); err != nil {
			return err
		}
	}
	return nil
}

// Idle reports whether no line is waiting for its last piece. Only then is it
// safe to save the position, because after a crash those pieces would be lost.
func (p *Processor) Idle() bool {
	return p.j.Empty()
}
