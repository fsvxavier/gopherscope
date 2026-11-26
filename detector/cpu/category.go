// File category.go holds the category rules of cpu (RFC-0004 §5 R2, R3, R5): CPU spent in a known library, charged to the user
// frame that calls it. It also holds the order of the rules that charge samples (R7), which every rule follows for itself, so that
// the result does not depend on the order in which Run gives the rules. The matching lives in detector/symbols.go.

package cpu

import (
	"context"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// category describes one category rule: the code it reports, the catalog that selects its samples, the catalog of the reflect split
// of its evidence (empty for none), the threshold, the guide, and the confidence it reports with. warmupLow lowers the confidence to
// low when the process is in warm-up (RFC-0003 R11).
type category struct {
	code       string
	catalog    string
	split      string
	threshold  string
	runbook    string
	confidence report.Confidence
	warmupLow  bool
}

// The three category rules. Thresholds are the ones of RFC-0004 §5 (serialization_share 0.15, regex_share 0.02, logging_share 0.10);
// confidence is the typical one of PRJ-04 §3.1: high for serialization and regex, medium for logging.
var (
	serialization = category{code: "cpu.serialization", catalog: "serialization", split: "reflect", threshold: "cpu.serialization_share",
		runbook: "cpu-serialization", confidence: report.ConfidenceHigh}
	regexCompile = category{code: "cpu.regex_compile", catalog: "regex", threshold: "cpu.regex_share",
		runbook: "cpu-regex-compile", confidence: report.ConfidenceHigh, warmupLow: true}
	logging = category{code: "cpu.logging", catalog: "logging", threshold: "cpu.logging_share",
		runbook: "cpu-logging", confidence: report.ConfidenceMedium}
)

// init declares the thresholds of the category rules (ADR-0013); each default is the one of RFC-0004 §5.
func init() {
	detector.DeclareThreshold("cpu.serialization_share", 0.15, "ratio", ratio)
	detector.DeclareThreshold("cpu.regex_share", 0.02, "ratio", ratio)
	detector.DeclareThreshold("cpu.logging_share", 0.10, "ratio", ratio)

	detector.Register(categoryRule{serialization})
	detector.Register(categoryRule{regexCompile})
	detector.Register(categoryRule{logging})
}

// categoryRule is the detector of one category. It implements detector.Detector.
type categoryRule struct{ c category }

// Code returns the problem code of the category.
func (r categoryRule) Code() string { return r.c.code }

// Needs lists the cpu profile, the only one the rules read.
func (categoryRule) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect applies the category rule to the cpu profile of b. When the total T is below cpu.min_cpu_total it returns the not-evaluated
// error of idleError (RFC-0004 §10.1, 2026-11-26). Otherwise it charges the samples that the rules before it in Order leave, and
// returns the findings of detectCategory.
func (r categoryRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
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
	return detectCategory(b, r.c, chargeBefore(r.c.code, b, t), t), nil
}

// Order returns the codes of the rules that charge samples, in the order of RFC-0004 §5 R7: R3, R2, R5, R4, R6, R1. A rule charges
// the samples it reports, and the rules after it do not see them. cpu.gc_pressure is listed here; its rule is BE-F1-007.
func Order() []string {
	return []string{regexCompile.code, serialization.code, logging.code, "cpu.gc_pressure", "cpu.busy_loop", "cpu.hot_path"}
}

// charge runs the rule of code, which marks in cl the samples it charges. A code with no charging rule does nothing.
func charge(code string, b *analysis.Bundle, t detector.Thresholds, cl *claims) {
	switch code {
	case regexCompile.code:
		detectCategory(b, regexCompile, cl, t)
	case serialization.code:
		detectCategory(b, serialization, cl, t)
	case logging.code:
		detectCategory(b, logging, cl, t)
	case "cpu.busy_loop":
		busyCharge(b, t, cl)
	}
}

// chargeBefore returns the claims of the rules that come before code in Order. It builds them from nothing on each call, so no state
// outlives the call and a second Run over the same bundle gives the same findings (RFC-0004 §5 R7).
func chargeBefore(code string, b *analysis.Bundle, t detector.Thresholds) *claims {
	cl := &claims{taken: map[int]bool{}}
	for _, c := range Order() {
		if c == code {
			break
		}
		charge(c, b, t, cl)
	}
	return cl
}

// detectCategory applies the rule c to the samples of b that cl does not hold. A sample whose catalog frame is on its stack is
// summed by its user site (ByUserFrame, RFC-0003 §5 R3); a site whose share of T passes c's threshold is reported, and the samples of
// that site are marked in cl, so the rules after c do not see them (R7). The evidence has the share, and for serialization the
// reflect share of the same site. Example: 2.0 s of 10.0 s in encoding/json under app/api.Render gives a share of 0.20, above 0.15.
// A site with no user frame is not reported, because the rule charges the person's code (R2). The confidence is c.confidence, and
// low when the process is in warm-up and c.warmupLow is set (R3, R11).
func detectCategory(b *analysis.Bundle, c category, cl *claims, t detector.Thresholds) []report.Finding {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil
	}
	total, err := v.Total(valueName)
	if err != nil || total <= 0 {
		return nil
	}
	match := detector.Symbols(c.catalog).Matcher(b.Meta().GoVersion)
	var hits, reflectHits []indexed
	var reflectMatch analysis.Matcher
	if c.split != "" {
		reflectMatch = detector.Symbols(c.split).Matcher(b.Meta().GoVersion)
	}
	for _, x := range sampled(v, cl) {
		if !match(x.s) {
			continue
		}
		hits = append(hits, x)
		if reflectMatch != nil && reflectMatch(x.s) {
			reflectHits = append(reflectHits, x)
		}
	}
	sites, _ := v.ByUserFrame(valueName, samplesOf(hits)) // cannot fail: Total has already found the value
	reflectSites, _ := v.ByUserFrame(valueName, samplesOf(reflectHits))
	reflectValue := map[report.Location]int64{}
	for _, st := range reflectSites {
		reflectValue[st.Location] = st.Value
	}

	thr := t.Get(c.threshold)
	windowNS := int64(b.Meta().Window)
	confidence, subtype := c.confidence, ""
	if c.warmupLow && b.Warmup() {
		// A compilation during warm-up is the expected use (PRJ-04 §6 rule 4): its own catalog entry says so (RFC-0015 §10.1).
		confidence, subtype = report.ConfidenceLow, "warmup"
	}
	fired := map[report.Location]bool{}
	var out []report.Finding
	for _, st := range sites {
		if st.Attribution != report.AttributionUser {
			continue
		}
		share := float64(st.Value) / float64(total)
		if share <= thr {
			continue
		}
		fired[st.Location] = true
		ev := []report.Evidence{{Metric: "share", Value: share, Unit: "ratio", Threshold: thr, WindowNS: windowNS}}
		if c.split != "" {
			ev = append(ev, report.Evidence{Metric: "reflect_share", Value: float64(reflectValue[st.Location]) / float64(total),
				Unit: "ratio", WindowNS: windowNS, Note: "share of the site with reflect on the stack; no threshold"})
		}
		out = append(out, report.Finding{
			Code:        c.code,
			Subtype:     subtype,
			Severity:    report.SeverityMedium,
			Confidence:  confidence,
			Location:    st.Location,
			Attribution: report.AttributionUser,
			Profile:     string(report.KindCPU),
			Evidence:    ev,
			Runbook:     c.runbook,
		})
	}
	// R7: the samples of each reported site are charged to this rule, so the rules after it skip them.
	for _, x := range hits {
		if loc, att, ok := x.s.Site(); ok && att == report.AttributionUser && fired[loc] {
			cl.mark(x.idx)
		}
	}
	return out
}
