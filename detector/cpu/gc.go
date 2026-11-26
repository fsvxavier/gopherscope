// File gc.go holds the rule cpu.gc_pressure (RFC-0004 §5 R4): the CPU that the process spends in the collector and in allocation. The
// problem belongs to the process, so the finding has no primary location; its evidence names the user sites that allocate most, and
// the allocation sites of allocs when the session has that profile.

package cpu

import (
	"context"
	"fmt"
	"slices"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// gcAllocators is how many user sites under runtime.mallocgc the evidence lists, the five largest (RFC-0004 §5 R4).
const gcAllocators = 5

// allocSpaceTop is how many alloc_space sites the evidence cites when the session has allocs (RFC-0004 §5 R4, RFC-0005 §5 R2).
const allocSpaceTop = 3

// gcPressure is the rule cpu.gc_pressure (RFC-0004 §5 R4). It implements detector.Detector.
type gcPressure struct{}

// init declares the threshold of R4 (ADR-0013); its default is the one of the table of RFC-0004 §5, and the rule is registered here.
func init() {
	detector.DeclareThreshold("cpu.gc_share", 0.25, "ratio", ratio)
	detector.Register(gcPressure{})
}

// Code returns "cpu.gc_pressure", the problem code of PRJ-04 §3.1.
func (gcPressure) Code() string { return "cpu.gc_pressure" }

// Needs lists the cpu profile, the only one the rule reads; allocs is read when the session has it.
func (gcPressure) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect applies R4 to the cpu profile of b. When the total T is below cpu.min_cpu_total it returns the not-evaluated error of idleError.
// Otherwise it charges the samples that the rules before it in Order leave, and returns the finding of gcCharge.
func (gcPressure) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil, nil
	}
	total, err := v.Total(valueName)
	if err != nil {
		return nil, err
	}
	if float64(total) < t.Get("cpu.min_cpu_total") {
		return nil, idleError(total, t)
	}
	return gcCharge(b, t, chargeBefore("cpu.gc_pressure", b, t)), nil
}

// gcCharge applies R4 to the samples of b that cl does not hold. The share is the value of the union of the samples of the gc catalog
// over T, so a sample with two collector frames counts once (RFC-0004 §5 R4). The rule reports when the share passes cpu.gc_share, with
// the malloc share kept apart, and it marks in cl the collector samples it reports, so that the rules after it in Order skip them (R7).
// Example: 1.8 s in gcBgMarkWorker and 0.9 s in gcAssistAlloc over a T of 10 s give 0.27, above 0.25 (RFC-0004 §5 R4); the malloc share
// of 1.2 s in runtime.mallocgc is 0.12 and is not added to it. A sample with a collector assist under mallocgc counts in both shares,
// because each sum tests the whole stack (TestMallocOverlapsGC). The allocators are the five largest user sites under mallocgc.
func gcCharge(b *analysis.Bundle, t detector.Thresholds, cl *claims) []report.Finding {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil
	}
	total, err := v.Total(valueName)
	if err != nil || total <= 0 {
		return nil
	}
	i := valueIndexOf(v, valueName)
	gc := detector.Symbols("gc").Matcher(b.Meta().GoVersion)
	malloc := detector.Symbols("malloc").Matcher(b.Meta().GoVersion)
	var gcHits, mallocHits []indexed
	var gcSum, mallocSum int64
	for _, x := range sampled(v, cl) {
		if gc(x.s) {
			gcHits = append(gcHits, x)
			gcSum += x.s.Values[i]
		}
		if malloc(x.s) {
			mallocHits = append(mallocHits, x)
			mallocSum += x.s.Values[i]
		}
	}
	thr := t.Get("cpu.gc_share")
	share := float64(gcSum) / float64(total)
	if share <= thr {
		return nil
	}
	for _, x := range gcHits {
		cl.mark(x.idx)
	}

	windowNS := int64(b.Meta().Window)
	ev := []report.Evidence{
		{Metric: "gc_share", Value: share, Unit: "ratio", Threshold: thr, WindowNS: windowNS},
		{Metric: "malloc_share", Value: float64(mallocSum) / float64(total), Unit: "ratio", WindowNS: windowNS,
			Note: "cost of allocating; includes collector assists under mallocgc, which also count in gc_share"},
	}
	for _, st := range topAllocators(v, valueName, samplesOf(mallocHits), gcAllocators) {
		ev = append(ev, report.Evidence{Metric: "allocator", Value: float64(st.Value) / float64(total), Unit: "ratio", WindowNS: windowNS,
			Note: siteNote(st.Location)})
	}
	if av, ok := b.View(report.KindAllocs); ok {
		for _, st := range topAllocators(av, "alloc_space", allSamples(av), allocSpaceTop) {
			ev = append(ev, report.Evidence{Metric: "alloc_space_top", Value: float64(st.Value), Unit: "bytes", WindowNS: windowNS,
				Note: siteNote(st.Location)})
		}
	}
	return []report.Finding{{
		Code:        "cpu.gc_pressure",
		Severity:    report.SeverityMedium,
		Confidence:  report.ConfidenceHigh,
		Attribution: report.AttributionUser,
		Profile:     string(report.KindCPU),
		Evidence:    ev,
		Runbook:     "cpu-gc-pressure",
	}}
}

// topAllocators returns the n largest user sites of samples for value, in the order of ByUserFrame, which is by value from the highest.
// A site with no user frame is left out: the rule names the code of the person. It returns nil when the view has no value named value.
func topAllocators(v *analysis.ProfileView, value string, samples []analysis.StackSample, n int) []analysis.SiteStat {
	sites, err := v.ByUserFrame(value, samples)
	if err != nil {
		return nil
	}
	var out []analysis.SiteStat
	for _, st := range sites {
		if st.Attribution == report.AttributionUser {
			out = append(out, st)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// allSamples returns every sample of v, in the order of the profile.
func allSamples(v *analysis.ProfileView) []analysis.StackSample {
	return v.Match(func(analysis.StackSample) bool { return true })
}

// valueIndexOf returns the position of the value named name in the samples of v. The caller has found the value already (Total), so the
// zero that max keeps for a missing name is never read.
func valueIndexOf(v *analysis.ProfileView, name string) int {
	return max(slices.IndexFunc(v.Values(), func(vt analysis.ValueType) bool { return vt.Name == name }), 0)
}

// siteNote writes a site as the evidence note shows it: the function, then the file and the line, as in "app/a.F1 main.go:11".
func siteNote(loc report.Location) string {
	return fmt.Sprintf("%s %s:%d", loc.Function, loc.File, loc.Line)
}
