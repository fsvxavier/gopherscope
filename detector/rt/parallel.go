// File parallel.go holds the rule conc.low_parallelism (RFC-0008 §5 R3): the processors stay mostly idle while a user synchronization
// point holds most of the blocked time. The location is that point, the first user frame of its stack. Both conditions are needed:
// an idle service has a low use too, so the rule also asks for the dominant wait (RFC-0008 §5 R3, §10.1 2026-11-27).

package rt

import (
	"context"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// lowParallelism is the rule conc.low_parallelism (RFC-0008 §5 R3). It implements detector.Detector.
type lowParallelism struct{}

// init registers the rule; its thresholds are declared in thresholds.go.
func init() { detector.Register(lowParallelism{}) }

// Code returns "conc.low_parallelism", the problem code of PRJ-04 §3.3.
func (lowParallelism) Code() string { return "conc.low_parallelism" }

// Needs lists the trace, which holds the busy time of the processors and the waits of the program.
func (lowParallelism) Needs() []report.Kind { return []report.Kind{report.KindTrace} }

// Detect applies R3 to the summary of the trace of b.
func (lowParallelism) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	s := b.Trace()
	if s == nil {
		return nil, nil
	}
	return parallelFindings(s, originUser(b), originProgram(b), t), nil
}

// syncReason reports whether a wait reason is a synchronization point of the program, one of the reasons registered in RFC-0008
// §10.1: a lock (sync) or a channel (chan receive, chan send). A sleep or a network wait is not one.
func syncReason(r string) bool {
	switch r {
	case "sync", "chan receive", "chan send":
		return true
	}
	return false
}

// parallelFindings applies R3 to s. The use is ProcBusy over Duration times Procs; the rule reports when it is below
// conc.parallel_min_util (strict) and a user synchronization point holds more than conc.parallel_wait_share (strict) of the blocked
// time. The blocked time is the sum of the waits of TopWaits whose stack has a frame of the program (program tells it), so the waits
// of the trace's own goroutines, which have only runtime frames, do not dilute the share. TopWaits lists only the longest waits
// (shortcut: the share is over the top waits, an upper bound of the true share; upgrade when tracex sums every wait).
// Example: with 8 processors over 10 s and 12 s busy the use is 0.15, below 0.30; a mutex in serial.work that holds 70% of the blocked
// time reports at its first user frame. A use of exactly 0.30 does not report.
func parallelFindings(s *tracex.Summary, user, program func(string) bool, t detector.Thresholds) []report.Finding {
	if s.Duration <= 0 || s.Procs <= 0 {
		return nil
	}
	u := float64(s.ProcBusy) / (float64(s.Duration) * float64(s.Procs))
	thrU, thrW := t.Get("conc.parallel_min_util"), t.Get("conc.parallel_wait_share")
	if u >= thrU {
		return nil
	}
	var blocked time.Duration
	for _, w := range s.TopWaits {
		if anyFrame(w.Stack, program) {
			blocked += w.Total
		}
	}
	if blocked <= 0 {
		return nil
	}
	var site tracex.Frame
	var share float64
	found := false
	for _, w := range s.TopWaits {
		f, ok := userFrame(w.Stack, user)
		if !syncReason(w.Reason) || !ok {
			continue
		}
		if sh := float64(w.Total) / float64(blocked); !found || sh > share {
			site, share, found = f, sh, true
		}
	}
	if !found || share <= thrW {
		return nil
	}
	win := int64(s.Duration)
	ev := []report.Evidence{
		{Metric: "idle_share", Value: 1 - u, Unit: "ratio", WindowNS: win, Note: partialNote(s)},
		{Metric: "utilization", Value: u, Unit: "ratio", Threshold: thrU, WindowNS: win},
		{Metric: "wait_share", Value: share, Unit: "ratio", Threshold: thrW, WindowNS: win},
	}
	return []report.Finding{{
		Code: "conc.low_parallelism", Severity: report.SeverityLow, Confidence: report.ConfidenceLow,
		Attribution: report.AttributionUser, Location: location(site), Profile: string(report.KindTrace),
		Evidence: ev, Runbook: "conc-low-parallelism",
	}}
}
