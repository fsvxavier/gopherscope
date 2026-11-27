// File trace.go collects the execution trace of a session as a step of the recipe: one window of the trace, or the recent trace of the
// flight recorder (RFC-0008 §5 R6, §6; ADR-0007).

package collector

import (
	"bytes"
	"context"
	"runtime/trace"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// traceStart and traceStop are the runtime calls that start and stop the execution trace. They are variables so the tests can
// replace them (RFC-0008 §9 T6).
var (
	traceStart = trace.Start
	traceStop  = trace.Stop
)

// collectTrace records the execution trace for window, or until ctx is cancelled, whichever comes first, and returns the bytes written.
// If a trace already runs in the process, the step is Skipped with the reason and the outside trace is left running (RFC-0008 §6).
// Example: window 5 s and no cancellation gives Duration close to 5 s and Data that tracex.Summarize reads.
func collectTrace(ctx context.Context, window time.Duration) Raw {
	r := Raw{Kind: report.KindTrace, TakenAt: time.Now()}
	var buf bytes.Buffer
	if err := traceStart(&buf); err != nil {
		r.Skipped = "execution trace already in use"
		return r
	}
	start := time.Now()
	func() {
		// traceStop returns only after every write to buf has completed, and the defer runs it on a panic too, so no trace is left on.
		defer traceStop()
		timer := time.NewTimer(window)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}()
	r.Duration = time.Since(start)
	r.Data = buf.Bytes()
	return r
}

// traceStep is the step of the trace kind: a new window of rc.TraceWindow, or with rc.RecentTrace a snapshot of the flight recorder,
// which opens no window (RFC-0008 §5 R6). Without a recorder the recent trace is Skipped with its reason.
func traceStep(rc Recipe) step {
	return step{kinds: []Kind{report.KindTrace}, run: func(ctx context.Context) []Raw {
		if !rc.RecentTrace {
			return []Raw{collectTrace(ctx, rc.TraceWindow)}
		}
		f := currentFlight()
		if f == nil {
			return []Raw{{Kind: report.KindTrace, TakenAt: time.Now(), Skipped: "flight recorder not enabled"}}
		}
		return []Raw{f.Snapshot()}
	}}
}
