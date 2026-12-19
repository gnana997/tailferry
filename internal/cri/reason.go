package cri

// Reason says why Parse refused a line. The values come from a small fixed
// list, so they are safe to use as map keys and, later, as metric labels.
type Reason string

// The reasons Parse can give, one for each part of a line.
const (
	ReasonFlag      Reason = "unknown_flag"
	ReasonStream    Reason = "unknown_stream"
	ReasonTime      Reason = "unknown_time_format"
	ReasonLogFormat Reason = "unknown_log_format"
)

// ParseError is the error Parse returns for an invalid line.
type ParseError struct {
	Reason Reason // the kind of problem, for counting
	Err    error  // the details, for people to read
}

// Error returns the reason and the details as one message.
func (e *ParseError) Error() string { return string(e.Reason) + ": " + e.Err.Error() }

// Unwrap lets errors.Is and errors.As look at the error inside.
func (e *ParseError) Unwrap() error { return e.Err }
