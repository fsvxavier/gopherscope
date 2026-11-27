// File sched.go holds the rule rt.sched_latency (RFC-0008 §5 R2): the wait of the goroutines that are ready and wait for a processor.
// The problem belongs to the process; the location is the user frame of the longest wait that has one, with attribution nearest and
// low confidence (ADR-0005, PRJ-04 §6). The summary keeps no stack of the runnable waits, so this location is a proxy (RFC-0008 §10.1).

package rt

import (
	"context"
	"fmt"
	"strings"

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

// schedFindings applies R2 to s. The rule reports when the 99th percentile of the wait passes rt.sched_p99, a strict comparison. With
// fewer waits than rt.sched_min_samples the percentile is not judged, and the error is the not-evaluated reason of the rule.
// The evidence is the p99 first, then p50, the maximum and GOMAXPROCS. user tells the user code for the location.
// Example: a p99 of 25 ms against a threshold of 10 ms reports, with p50 1 ms and the maximum 40 ms; a p99 of exactly 10 ms does not.
func schedFindings(s *tracex.Summary, user func(string) bool, t detector.Thresholds) ([]report.Finding, error) {
	h := s.RunnableWait
	if minN := int64(t.Get("rt.sched_min_samples")); h.N < minN {
		return nil, detector.NotEvaluable(fmt.Sprintf("rt.sched_latency: %d esperas, abaixo de rt.sched_min_samples (%d)", h.N, minN))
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
	// Without a user frame the problem has no site: user attribution and no location, as cpu.gc_pressure (RFC-0008 §10.1).
	if loc, ok := waitLocation(s, user); ok {
		// The summary keeps no stack of the runnable waits, so the location is the proxy of §10.1: low confidence and a note.
		f.Location, f.Attribution, f.Confidence = loc, report.AttributionNearest, report.ConfidenceLow
		ev[0].Note = strings.TrimSpace(ev[0].Note + " approximate location: longest blocked wait of the program, not a runnable wait")
	}
	return []report.Finding{f}, nil
}

// waitLocation returns the location of the longest wait of the program whose stack has a user frame (RFC-0008 §10.1, 2026-11-27:
// the summary keeps the stacks of the blocked waits only). TopWaits is sorted by Total, so the first one found is the longest.
func waitLocation(s *tracex.Summary, user func(string) bool) (report.Location, bool) {
	for _, w := range s.TopWaits {
		if f, ok := userFrame(w.Stack, user); ok {
			return location(f), true
		}
	}
	return report.Location{}, false
}
