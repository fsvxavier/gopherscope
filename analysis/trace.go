// File trace.go holds Bundle.Trace and Bundle.TraceErr: the summary of the execution trace of the session, read once by tracex
// (RFC-0008 §4.1, §5 R4 and R5). The trace is not a pprof profile, so Load keeps its bytes and this file reads them.

package analysis

import (
	"bytes"
	"context"
	"errors"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// readTrace runs tracex.Summarize over the kept bytes of the trace, once. The context is Background: the read is bounded by
// trace.max_trace_bytes, not by the session. shortcut: a session cancelled during the read waits for it to end; upgrade when Summarize
// takes a threshold and a context from the session.
func (b *Bundle) readTrace() {
	b.traceOnce.Do(func() {
		if b.trace == nil {
			return
		}
		b.traceSum, b.traceErr = tracex.Summarize(context.Background(), bytes.NewReader(b.trace))
		b.trace = nil
	})
}

// Trace returns the summary of the execution trace of the session, read once. It is nil when the session has no trace or when the
// read failed before any summary (TraceErr tells why). A truncated trace returns its partial summary, with Partial set.
// Example: a trace of 5 s that the session took returns a Summary whose Duration is close to 5 s.
func (b *Bundle) Trace() *tracex.Summary {
	b.readTrace()
	return b.traceSum
}

// TraceErr returns the error of the read of the trace, or nil. It is tracex.ErrTruncated when the summary is partial, and
// tracex.ErrUnsupported when the bytes are not a trace (RFC-0008 §5 R5).
func (b *Bundle) TraceErr() error {
	b.readTrace()
	return b.traceErr
}

// HasKind reports whether the session holds the kind k that a rule needs: a View for a pprof kind, and for the trace a summary
// that a rule can judge, which is a summary read whole or cut by the byte limit (ErrTruncated, a warning and not a failure).
func (b *Bundle) HasKind(k report.Kind) bool {
	if k != report.KindTrace {
		_, ok := b.View(k)
		return ok
	}
	if b.Trace() == nil {
		return false
	}
	err := b.TraceErr()
	return err == nil || errors.Is(err, tracex.ErrTruncated)
}

// Origin classifies a function of a frame of the trace by its import path, with the rules of RFC-0003 §5 R2 and the options of
// the session (its main module and its user packages). The detectors of trace need it to find the user synchronization point.
func (b *Bundle) Origin(function string) report.Origin {
	return originOf(function, b.opts)
}

// PackageOf returns the import path of the package of a function name, as Location.Package is written (DER-02 §4).
func PackageOf(function string) string {
	return pkgPath(function)
}
