// File sched.go holds the rule rt.sched_latency (RFC-0008 §5 R2): the wait of the goroutines that are ready and wait for a processor.
// The problem belongs to the process; the location is the user function whose runnable waits add up to the most time, read from the
// stacks of TopRunnable, with the attribution of the user and the confidence of the catalog (ADR-0005, PRJ-04 §6; RFC-0008 §10.1,
// BE-F5-013). The blocked waits of TopWaits do not place the problem: they are the wait that the program chose, not the ready one.

package rt

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// schedLatency is the rule rt.sched_latency (RFC-0008 §5 R2). It implements detector.Detector.
type schedLatency struct{}

// init registers the rule; its thresholds are declared in thresholds.go.
func init() { detector.Register(schedLatency{}) }

// Code returns "rt.sched_latency", the problem code of PRJ-04 §3.5.
func (schedLatency) Code() string { return "rt.sched_latency" }

// Needs lists the trace, which holds the histogram of the waits for a processor.
func (schedLatency) Needs() []report.Kind { return []report.Kind{report.KindTrace} }

// Detect applies R2 to the summary of the trace of b.
func (schedLatency) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	s := b.Trace()
	if s == nil {
		return nil, nil
	}
	return schedFindings(s, originUser(b), t)
}

// schedFindings applies R2 to s. The histogram holds the ready waits of the program's goroutines only (RFC-0008 §10.1, BE-F5-014): the
// runtime's own goroutines and the trace reader's are left out, and so are the waits of a goroutine the trace never gave a stack. The
// rule reports when the 99th percentile of the wait passes rt.sched_p99, a strict comparison. With fewer waits than rt.sched_min_samples
// the percentile is not judged, and the error is the not-evaluated reason of the rule.
// The evidence is the p99 first, then p50, the maximum and GOMAXPROCS. user tells the user code for the location.
// Example: a p99 of 25 ms against a threshold of 10 ms reports, with p50 1 ms and the maximum 40 ms; a p99 of exactly 10 ms does not.
func schedFindings(s *tracex.Summary, user func(string) bool, t detector.Thresholds) ([]report.Finding, error) {
	h := s.RunnableWait
	if minN := int64(t.Get("rt.sched_min_samples")); h.N < minN {
		return nil, detector.NotEvaluable(fmt.Sprintf("rt.sched_latency: %d waits, below rt.sched_min_samples (%d)", h.N, minN))
	}
	p99 := h.Quantile(0.99)
	thr := t.Get("rt.sched_p99")
	if float64(p99) <= thr {
		return nil, nil
	}
	win := int64(s.Duration)
	ev := []report.Evidence{
		{Metric: "runnable_wait_p99", Value: float64(p99), Unit: "nanoseconds", Threshold: thr, WindowNS: win, Note: partialNote(s)},
		{Metric: "runnable_wait_p50", Value: float64(h.Quantile(0.5)), Unit: "nanoseconds", WindowNS: win},
		{Metric: "runnable_wait_max", Value: float64(h.Max), Unit: "nanoseconds", WindowNS: win},
		{Metric: "gomaxprocs", Value: float64(s.Procs), Unit: "count", WindowNS: win},
	}
	f := report.Finding{
		Code: "rt.sched_latency", Severity: report.SeverityMedium, Confidence: report.ConfidenceMedium,
		Profile: string(report.KindTrace), Runbook: "rt-sched-latency", Attribution: report.AttributionUser, Evidence: ev,
	}
	// Without a user frame in any runnable wait the problem has no site: user attribution and no location, as cpu.gc_pressure
	// (RFC-0008 §10.1). With one, the location is the user function with the most runnable time, and its confidence is the catalog's.
	if loc, ok := runnableLocation(s, user); ok {
		f.Location = loc
	}
	return []report.Finding{f}, nil
}

// runnableLocation returns the location of R2 (RFC-0008 §10.1, BE-F5-013): the user function whose runnable waits in TopRunnable add
// up to the most time, and the line of its longest wait. TopRunnable is sorted by Total, so the first wait of a function is its longest.
// Example: y.Y with one wait of 5 s and x.X with waits of 4 s and 2 s give x.X, at the line of the 4 s wait, because 6 s is more than 5 s.
// A tie goes to the name that sorts first, so that the location is the same on every run.
func runnableLocation(s *tracex.Summary, user func(string) bool) (report.Location, bool) {
	sum := map[string]time.Duration{}
	first := map[string]tracex.Frame{}
	for _, w := range s.TopRunnable {
		f, ok := userFrame(w.Stack, user)
		if !ok {
			continue
		}
		if _, seen := first[f.Function]; !seen {
			first[f.Function] = f
		}
		sum[f.Function] += w.Total
	}
	var best string
	var most time.Duration
	for _, fn := range slices.Sorted(maps.Keys(first)) {
		if sum[fn] > most {
			best, most = fn, sum[fn]
		}
	}
	if best == "" {
		return report.Location{}, false
	}
	return location(first[best]), true
}
