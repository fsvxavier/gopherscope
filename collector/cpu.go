// File cpu.go collects one CPU profile over a window, stopping early when the context is cancelled (RFC-0002 §5 R1, R8).

package collector

import (
	"bytes"
	"context"
	"runtime/pprof"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// startCPU and stopCPU are the runtime calls that start and stop the CPU profiler. They are variables so the tests can
// check that a profile started by the application is not stopped by the collector (RFC-0002 §9 T5).
var (
	startCPU = pprof.StartCPUProfile
	stopCPU  = pprof.StopCPUProfile
)

// collectCPU runs the CPU profiler for window, or until ctx is cancelled, whichever comes first, and returns the gzip-framed
// profile with the time it really ran. If the profiler is already running (the application started it), the step is Skipped
// with the reason, the session goes on, and the outside profile is left running (RFC-0002 §5 R1, ADR-0006).
// Example: window 30 s and no cancellation gives Duration close to 30 s and Data with the samples of those 30 s.
func collectCPU(ctx context.Context, window time.Duration) Raw {
	r := Raw{Kind: report.KindCPU, TakenAt: time.Now()}
	var buf bytes.Buffer
	if err := startCPU(&buf); err != nil {
		r.Skipped = "cpu profile already in use"
		return r
	}
	start := time.Now()
	timer := time.NewTimer(window)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
	// StopCPUProfile returns only after every write to buf has completed, so reading buf here is safe.
	stopCPU()
	r.Duration = time.Since(start)
	r.Data = buf.Bytes()
	return r
}
