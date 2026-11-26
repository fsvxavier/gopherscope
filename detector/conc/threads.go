// File threads.go holds the conc.thread_creation rule: the count of system threads that the threadcreate profile gives, against GOMAXPROCS
// times threads_factor (RFC-0006 §5 R6, ADR-0013).

package conc

import (
	"context"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of conc.thread_creation (RFC-0006 §5 R6, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thThreadsFactor = "conc.threads_factor"
	thThreadsMin    = "conc.threads_min"
)

// threadsValue is the value name of the threadcreate profile: the number of threads created under each stack.
const threadsValue = "threadcreate"

// init declares the thresholds of the rule with their defaults and domains, and registers the rule. It runs before any detector is used,
// as detector.Register requires.
func init() {
	detector.DeclareThreshold(thThreadsFactor, 10, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thThreadsMin, 100, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.Register(threads)
}

// threadsRule is the conc.thread_creation detector. It is stateless: the thresholds come with each call.
type threadsRule struct{}

// threads is the registered instance of the rule.
var threads threadsRule

// Code returns the problem code of the rule, conc.thread_creation (PRJ-04 §3 P-CON-06).
func (threadsRule) Code() string { return "conc.thread_creation" }

// Needs lists the threadcreate profile, the only source of the thread count.
func (threadsRule) Needs() []report.Kind { return []report.Kind{report.KindThreadCreate} }

// Detect applies R6 to b. The rule fires when the threads created are above GOMAXPROCS × threads_factor and above threads_min. Its
// location is the heaviest stack, charged as user or nearest (ADR-0005). The finding is medium in severity and in confidence: the profile
// says where the threads were created, and cgo or blocking I/O under load is the usual cause, not a leak.
// Example: with GOMAXPROCS 8 and the defaults, 120 threads are above 8 × 10 = 80 and above 100, so the finding fires; 100 threads do not,
// because they are not above 100. A process with GOMAXPROCS 0 is not evaluable: the limit is unknown.
func (threadsRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, ok := b.View(report.KindThreadCreate)
	if !ok {
		return nil, nil
	}
	procs := b.Meta().GOMAXPROCS
	if procs <= 0 {
		return nil, detector.NotEvaluable("GOMAXPROCS unknown")
	}
	// shortcut: Total fails only for a view without the value name, which a threadcreate view always has.
	total, _ := v.Total(threadsValue)
	limit := float64(procs) * t.Get(thThreadsFactor)
	if float64(total) <= limit || float64(total) <= t.Get(thThreadsMin) {
		return nil, nil
	}
	loc, att := heaviestSite(v)
	return []report.Finding{{
		Code:        "conc.thread_creation",
		Severity:    report.SeverityMedium,
		Confidence:  report.ConfidenceMedium,
		Location:    loc,
		Attribution: att,
		Profile:     string(report.KindThreadCreate),
		Evidence: []report.Evidence{
			{Metric: "threadcreate_total", Value: float64(total), Unit: "count", Threshold: limit},
			{Metric: "gomaxprocs", Value: float64(procs), Unit: "count"},
		},
	}}, nil
}

// heaviestSite returns the site of the sample of v with the most threads, as siteOf gives it. The threadcreate profile has one value,
// so value 0 of each sample is its thread count.
func heaviestSite(v *analysis.ProfileView) (report.Location, report.Attribution) {
	var best analysis.StackSample
	for _, s := range v.Match(all) {
		if len(s.Values) > 0 && (len(best.Values) == 0 || s.Values[0] > best.Values[0]) {
			best = s
		}
	}
	return siteOf(best.Stack)
}
