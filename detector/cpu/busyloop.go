// File busyloop.go holds the rule cpu.busy_loop (RFC-0004 §5 R6): a user loop that keeps a core busy in a shallow, constant
// stack, with no wait on its way.

package cpu

import (
	"context"
	"fmt"
	"strings"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// busyLoop is the rule cpu.busy_loop (RFC-0004 §5 R6). It implements detector.Detector.
type busyLoop struct{}

// Code returns "cpu.busy_loop", the problem code of PRJ-04 §3.1.
func (busyLoop) Code() string { return "cpu.busy_loop" }

// Needs lists the cpu profile, the only one the rule reads.
func (busyLoop) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect applies R6 to the cpu profile of b. A user function fires when its flat time divided by the window W is at least
// cpu.busy_core_fraction (0.9 of a core by default; "pelo menos" in R6, so exactly 0.9 fires), when the frames below it are at most
// cpu.busy_max_depth (4) deep, when they form at most cpu.busy_max_stacks (3) distinct stacks, and when none of its samples
// passes through a wait function. Example: a loop with 9.5 s of flat time in a 10 s window is 0.95 of a core; with one stack
// main.worker below it, depth 1, it fires with medium confidence, because a heavy computation has the same shape (R6).
// When the total T is below cpu.min_cpu_total the profile is idle, and the rule returns the not-evaluated error of idleError.
// The samples of a reported loop are charged to this rule, so cpu.hot_path skips them (RFC-0004 §5 R7). Detect returns an error when
// the window of the session is zero, since a fraction of a core needs it, and when the profile has no value cpu.
func (busyLoop) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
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
	if b.Meta().Window <= 0 {
		return nil, fmt.Errorf("cpu.busy_loop: janela da sessão zero; sem ela não há fração de núcleo")
	}
	return busyCharge(b, t, chargeBefore("cpu.busy_loop", b, t)), nil
}

// busyCharge applies R6 to the samples of b that cl does not hold, and marks in cl the samples of each loop it reports, so that
// cpu.hot_path, which comes after it in Order, skips them (R7). It reports nothing when the window is zero: a rule that only charges
// (cpu.hot_path reads the claims) must not fail on the window, and a loop without a window has no fraction of a core.
func busyCharge(b *analysis.Bundle, t detector.Thresholds, cl *claims) []report.Finding {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil
	}
	w := b.Meta().Window
	if w <= 0 {
		return nil
	}
	wait := detector.Symbols("wait").Matcher(b.Meta().GoVersion)
	keys, groups := leafGroups(sampled(v, cl))
	var out []report.Finding
	for _, fn := range keys {
		group := groups[fn]
		sites, _ := v.ByUserFrame(valueName, samplesOf(group)) // cannot fail: Total has already found the value
		var flat int64
		for _, st := range sites {
			flat += st.Value
		}
		frac := float64(flat) / float64(w)
		if frac < t.Get("cpu.busy_core_fraction") || !shallowAndConstant(group, t) || anyWait(group, wait) {
			continue
		}
		for _, x := range group {
			cl.mark(x.idx)
		}
		out = append(out, report.Finding{
			Code:        "cpu.busy_loop",
			Severity:    report.SeverityMedium,
			Confidence:  report.ConfidenceMedium,
			Location:    sites[0].Location,
			Attribution: report.AttributionUser,
			Profile:     string(report.KindCPU),
			Evidence: []report.Evidence{{
				Metric:    "core_fraction",
				Value:     frac,
				Unit:      "ratio",
				Threshold: t.Get("cpu.busy_core_fraction"),
				WindowNS:  int64(w),
			}},
		})
	}
	return out
}

// shallowAndConstant reports whether the frames below the leaf of each sample of group are at most cpu.busy_max_depth deep, and
// whether they form at most cpu.busy_max_stacks distinct stacks. The stack below the loop is what "rasa e constante" means in
// R6; the two limits are the ones registered in RFC-0004 §10.1.
func shallowAndConstant(group []indexed, t detector.Thresholds) bool {
	maxDepth := t.Get("cpu.busy_max_depth")
	maxStacks := int(t.Get("cpu.busy_max_stacks"))
	distinct := map[string]bool{}
	for _, x := range group {
		if float64(len(x.s.Stack)-1) > maxDepth {
			return false
		}
		names := make([]string, 0, len(x.s.Stack)-1)
		for _, f := range x.s.Stack[1:] {
			names = append(names, f.Function)
		}
		distinct[strings.Join(names, "\x00")] = true
	}
	return len(distinct) <= maxStacks
}

// anyWait reports whether a sample of group passes through a wait function, anywhere in its stack: a goroutine that waits is
// not spinning (R6).
func anyWait(group []indexed, wait analysis.Matcher) bool {
	for _, x := range group {
		if wait(x.s) {
			return true
		}
	}
	return false
}
