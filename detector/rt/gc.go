// File gc.go holds the rule rt.gc_latency (RFC-0008 §5 R1): the share of the trace that the collector and the mark assists take. The
// problem belongs to the process, so the location is the user site that allocates most, and it is a place to look, not a cause
// (PRJ-04 §6). Without the allocs profile of the session there is no site, and the confidence is low.

package rt

import (
	"context"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// gcLatency is the rule rt.gc_latency (RFC-0008 §5 R1). It implements detector.Detector.
type gcLatency struct{}

// init registers the rule; its thresholds are declared in thresholds.go.
func init() { detector.Register(gcLatency{}) }

// Code returns "rt.gc_latency", the problem code of PRJ-04 §3.5.
func (gcLatency) Code() string { return "rt.gc_latency" }

// Needs lists the trace: the rule reads its summary, and the allocs profile only when the session has it.
func (gcLatency) Needs() []report.Kind { return []report.Kind{report.KindTrace} }

// Detect applies R1 to the summary of the trace of b, with the allocs profile of b when it has one.
func (gcLatency) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	s := b.Trace()
	if s == nil {
		return nil, nil
	}
	var alloc *analysis.ProfileView
	if v, ok := b.View(report.KindAllocs); ok {
		alloc = v
	}
	return gcFindings(s, alloc, t), nil
}

// gcTime sums the time of the collection cycles (the concurrent mark phases and the stop-the-world pauses) and the time of the
// mark assists, which tracex keeps apart (RFC-0008 §5 R1). The sweep is not in the summary.
func gcTime(s *tracex.Summary) (cycle, assist time.Duration) {
	for _, r := range s.GCRanges {
		d := r.End - r.Start
		switch {
		case r.Assist:
			assist += d
		case strings.HasPrefix(r.Name, "GC concurrent mark phase"), strings.HasPrefix(r.Name, "stop-the-world (GC"):
			cycle += d
		}
	}
	return cycle, assist
}

// gcFindings applies R1 to the summary s. The rule reports when the share of the cycles passes rt.gc_time_share or the share of the
// assists passes rt.gc_assist_share; both comparisons are strict. The first evidence is the share of the cycles, which the catalog
// shows as the value of the problem. alloc is the allocs profile of the session, or nil; its largest user alloc_space site is the
// location.
// Example: 1.5 s of cycles in a trace of 10 s gives a share of 0.15, above 0.10, so the rule reports (RFC-0008 §5 R1). A share of
// exactly 0.10 does not report.
func gcFindings(s *tracex.Summary, alloc *analysis.ProfileView, t detector.Thresholds) []report.Finding {
	if s.Duration <= 0 {
		return nil
	}
	cycle, assist := gcTime(s)
	d := float64(s.Duration)
	timeShare, assistShare := float64(cycle)/d, float64(assist)/d
	thrTime, thrAssist := t.Get("rt.gc_time_share"), t.Get("rt.gc_assist_share")
	if timeShare <= thrTime && assistShare <= thrAssist {
		return nil
	}
	win := int64(s.Duration)
	ev := []report.Evidence{
		{Metric: "gc_time_share", Value: timeShare, Unit: "ratio", Threshold: thrTime, WindowNS: win},
		{Metric: "gc_assist_share", Value: assistShare, Unit: "ratio", Threshold: thrAssist, WindowNS: win},
	}
	f := report.Finding{
		Code: "rt.gc_latency", Severity: report.SeverityMedium, Confidence: report.ConfidenceLow,
		Profile: string(report.KindTrace), Runbook: "rt-gc-latency", Attribution: report.AttributionUser,
	}
	if site, ok := topAllocSite(alloc); ok {
		f.Location, f.Confidence = site, report.ConfidenceMedium
	} else {
		ev[0].Note = "collect allocs in the same session to point at the allocator"
	}
	if n := partialNote(s); n != "" {
		ev[0].Note = strings.TrimSpace(ev[0].Note + " " + n)
	}
	f.Evidence = ev
	return []report.Finding{f}
}

// topAllocSite returns the location of the user site with the largest alloc_space in the allocs profile, and false when there is no
// profile or no user site. It is the site the rule names as the place (PRJ-04 §6).
func topAllocSite(alloc *analysis.ProfileView) (report.Location, bool) {
	if alloc == nil {
		return report.Location{}, false
	}
	sites, err := alloc.ByUserFrame("alloc_space", alloc.Match(func(analysis.StackSample) bool { return true }))
	if err != nil {
		return report.Location{}, false
	}
	for _, st := range sites {
		if st.Attribution == report.AttributionUser {
			return st.Location, true
		}
	}
	return report.Location{}, false
}
