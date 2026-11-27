// File errors.go declares the sentinel errors of tracex: the input is not a trace this reader can read, or it ends before its last event.

package tracex

import "errors"

// ErrUnsupported means the input is not an execution trace this reader can read: its header is wrong, or the reader panicked.
// Summarize returns it with no summary, so the detectors of trace report "not evaluated" (RFC-0008 §5 R5).
var ErrUnsupported = errors.New("tracex: unsupported trace format")

// ErrTruncated means the trace ends in the middle of a batch, or a batch is damaged. Summarize returns it together with a partial
// summary, whose Partial field is true and whose Warning says where the read stopped.
var ErrTruncated = errors.New("tracex: trace truncated or damaged")
