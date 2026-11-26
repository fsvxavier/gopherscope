// File detector.go declares the Detector interface, its registry, and Run, which evaluates the detectors
// against a Bundle and merges their findings (RFC-0003 §4.1 and §5 R9, R10; ADR-0004).

package detector

import (
	"context"
	"fmt"
	"sort"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// Detector is one rule of the catalog. It reads the profiles it needs from the Bundle and returns each
// problem it finds with its evidence (RFC-0003 §4.1, ADR-0004). Code is the problem code of PRJ-04 §3,
// such as "cpu.hot_path".
type Detector interface {
	// Code returns the problem code of the rule, such as "cpu.hot_path".
	Code() string
	// Needs lists the profile kinds the rule reads. Run does not call Detect when one of them is missing.
	Needs() []report.Kind
	// Detect applies the rule to b with the thresholds t and returns its findings.
	Detect(ctx context.Context, b *analysis.Bundle, t Thresholds) ([]report.Finding, error)
}

// detectors is the registry filled by Register, in registration order. Default sorts a copy of it by code.
var detectors []Detector

// Register adds d to the registry. It panics when another detector has the same code, because two rules
// with one code would make the report ambiguous (ADR-0004 §1).
func Register(d Detector) {
	for _, have := range detectors {
		if have.Code() == d.Code() {
			panic(fmt.Sprintf("detector: duplicate code %q", d.Code()))
		}
	}
	detectors = append(detectors, d)
}

// Default returns the registered detectors sorted by Code, so the order does not depend on the order of
// registration (RFC-0003 §5 R10).
func Default() []Detector {
	out := append([]Detector(nil), detectors...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Code() < out[j].Code() })
	return out
}

// Run evaluates ds against b with the thresholds t. It runs the rules one at a time, sorted by Code whatever
// the order of ds (RFC-0003 §5 R10), and returns their findings merged with Merge (R9). A rule whose Needs
// are missing from b, that returns an error, or that panics is listed in notEvaluated with its reason, and
// the other rules still run (RFC-0012 §5 R7). When ctx is canceled, Run calls no more rules: the rest are listed
// in notEvaluated with the reason "canceled", and err wraps the context error. Run starts no goroutine.
func Run(ctx context.Context, ds []Detector, b *analysis.Bundle, t Thresholds) (findings []report.Finding, notEvaluated []report.NotEvaluated, err error) {
	sorted := append([]Detector(nil), ds...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Code() < sorted[j].Code() })
	var all []report.Finding
	for _, d := range sorted {
		if e := ctx.Err(); e != nil {
			err = fmt.Errorf("detector: run stopped: %w", e)
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: d.Code(), Reason: "canceled: " + e.Error()})
			continue
		}
		if kind, ok := missing(d, b); ok {
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: d.Code(), Reason: fmt.Sprintf("profile %s not collected", kind)})
			continue
		}
		fs, reason := runOne(ctx, d, b, t)
		if reason != "" {
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: d.Code(), Reason: reason})
			continue
		}
		all = append(all, fs...)
	}
	return Merge(all), notEvaluated, err
}

// missing returns the first kind that d needs and b does not hold, and whether there is one.
func missing(d Detector, b *analysis.Bundle) (report.Kind, bool) {
	for _, k := range d.Needs() {
		if _, ok := b.View(k); !ok {
			return k, true
		}
	}
	return "", false
}

// runOne calls d.Detect. An error or a panic is returned as the reason the rule did not finish, so one
// broken rule cannot stop the others (RFC-0012 §5 R7).
func runOne(ctx context.Context, d Detector, b *analysis.Bundle, t Thresholds) (fs []report.Finding, reason string) {
	defer func() {
		if r := recover(); r != nil {
			fs, reason = nil, fmt.Sprintf("panic: %v", r)
		}
	}()
	fs, err := d.Detect(ctx, b, t)
	if err != nil {
		return nil, "error: " + err.Error()
	}
	return fs, ""
}
