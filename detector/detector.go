// File detector.go declares the Detector interface, its registry, and Run, which evaluates the detectors
// against a Bundle and merges their findings (RFC-0003 §4.1 and §5 R9, R10; ADR-0004).

package detector

import (
	"context"
	"errors"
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
// with one code would make the report ambiguous (ADR-0004 §1). Call it from init only: the registry has no
// lock (shortcut: a mutex, when a detector is registered while a session runs; upgrade when plugins load at run time).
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

// errNilBundle is the error of Run when it is given no Bundle.
var errNilBundle = errors.New("detector: Run needs a Bundle, got nil")

// ErrNotEvaluable means a rule has nothing to judge in this session, such as an idle profile (RFC-0004 §10.1, 2026-11-26).
// It is not a failure: Run lists the rule in notEvaluated with the message of the error, and the other rules still run.
var ErrNotEvaluable = errors.New("detector: rule not evaluable")

// notEvaluable is the error that NotEvaluable returns: its message is the reason, and it wraps ErrNotEvaluable.
type notEvaluable struct{ reason string }

func (e *notEvaluable) Error() string { return e.reason }

// Unwrap returns ErrNotEvaluable, so errors.Is recognizes the error.
func (e *notEvaluable) Unwrap() error { return ErrNotEvaluable }

// NotEvaluable returns an error that wraps ErrNotEvaluable whose message is reason, for a rule that cannot judge the session.
// Example: NotEvaluable("idle: cpu total 500ms below 1s") makes Run list the rule with that reason and no "error:" prefix.
func NotEvaluable(reason string) error { return &notEvaluable{reason: reason} }

// entry is a rule with its code read once, before the run.
type entry struct {
	d    Detector
	code string
}

// Run evaluates ds against b with the thresholds t. It returns an error, and no findings, when b is nil. Otherwise
// it runs the rules one at a time, sorted by Code whatever the order of ds (RFC-0003 §5 R10), and returns their
// findings merged with Merge (R9). A rule whose Needs are missing from b (with the reason of the skip, when the
// capture skipped it), that returns an error, or that panics is listed in notEvaluated with its reason, and the
// other rules still run (RFC-0012 §5 R7). When ctx is canceled, or a rule returns a context error, Run calls no
// more rules: the rest are listed in notEvaluated with the reason "canceled", and err wraps the context error.
// Run starts no goroutine.
func Run(ctx context.Context, ds []Detector, b *analysis.Bundle, t Thresholds) (findings []report.Finding, notEvaluated []report.NotEvaluated, err error) {
	if b == nil {
		return nil, nil, errNilBundle
	}
	var list []entry
	for _, d := range ds {
		code, reason := codeOf(d)
		if reason != "" {
			notEvaluated = append(notEvaluated, report.NotEvaluated{Reason: reason})
			continue
		}
		list = append(list, entry{d: d, code: code})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].code < list[j].code })
	var all []report.Finding
	var cause error
	for _, en := range list {
		if cause == nil {
			cause = ctx.Err()
		}
		if cause != nil {
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: en.code, Reason: "canceled: " + cause.Error()})
			continue
		}
		fs, reason, stop := runOne(ctx, en.d, b, t)
		if stop != nil {
			cause = stop
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: en.code, Reason: "canceled: " + stop.Error()})
			continue
		}
		if reason != "" {
			notEvaluated = append(notEvaluated, report.NotEvaluated{Code: en.code, Reason: reason})
			continue
		}
		all = append(all, fs...)
	}
	if cause != nil {
		err = fmt.Errorf("detector: run stopped: %w", cause)
	}
	return Merge(all), notEvaluated, err
}

// codeOf returns the code of d. When Code panics it returns the reason instead, so one broken rule cannot
// stop the run (RFC-0012 §5 R7).
func codeOf(d Detector) (code, reason string) {
	defer func() {
		if r := recover(); r != nil {
			code, reason = "", fmt.Sprintf("panic: %v", r)
		}
	}()
	return d.Code(), ""
}

// missing returns the first kind that d needs and b does not hold, with the reason the capture gave for skipping
// it when there is one, and whether there is a missing kind.
func missing(d Detector, b *analysis.Bundle) (report.Kind, string, bool) {
	for _, k := range d.Needs() {
		if !b.HasKind(k) {
			return k, missingReason(b, k), true
		}
	}
	return "", "", false
}

// missingReason is the reason a kind is missing: the reason of its skip at capture, or for a trace that could not be read, the read
// error (RFC-0008 §5 R5, so the report says "não avaliado: <motivo>").
func missingReason(b *analysis.Bundle, k report.Kind) string {
	if r := b.Skipped()[k]; r != "" {
		return r
	}
	if k == report.KindTrace && b.Trace() == nil {
		if err := b.TraceErr(); err != nil {
			return "trace não lido: " + err.Error()
		}
	}
	return ""
}

// runOne runs one rule under a recover: its Needs, the check for the missing profiles, and Detect. It returns the
// findings, or the reason the rule did not finish. When Detect returns a context error, it returns that error as
// stop, and Run stops the run with it (B3 of the PR 10 review).
func runOne(ctx context.Context, d Detector, b *analysis.Bundle, t Thresholds) (fs []report.Finding, reason string, stop error) {
	defer func() {
		if r := recover(); r != nil {
			fs, reason, stop = nil, fmt.Sprintf("panic: %v", r), nil
		}
	}()
	if kind, why, ok := missing(d, b); ok {
		return nil, notCollected(kind, why), nil
	}
	fs, err := d.Detect(ctx, b, t)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, "", err
	}
	if errors.Is(err, ErrNotEvaluable) {
		return nil, err.Error(), nil
	}
	if err != nil {
		return nil, "error: " + err.Error(), nil
	}
	return fs, "", nil
}

// notCollected is the reason of a rule whose profile is missing, with the reason of the skip when the capture gave one.
func notCollected(kind report.Kind, why string) string {
	if why == "" {
		return fmt.Sprintf("profile %s not collected", kind)
	}
	return fmt.Sprintf("profile %s not collected: %s", kind, why)
}
