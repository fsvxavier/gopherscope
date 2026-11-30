// File nplus.go holds the io.n_plus_one rule (RFC-0007 §5 R3, ADR-0013): a concentration of the database/sql samples in one caller, which
// is the signature of a query made once per item of a loop. The CPU profile does not show the loop, so the confidence is always low.

package ioint

import (
	"cmp"
	"context"
	"slices"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of io.n_plus_one (RFC-0007 §5 R3). Their defaults are declared in init.
const (
	thNPlusShare    = "io.nplus_share"
	thNPlusMinShare = "io.nplus_min_share"
)

// valueCPU is the name of the cpu value of a CPU profile, the one that R3 weighs.
const valueCPU = "cpu"

// init declares the thresholds of R3 and registers the rule.
func init() {
	detector.DeclareThreshold(thNPlusShare, 0.60, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareThreshold(thNPlusMinShare, 0.10, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.Register(nPlus{})
}

// nPlus is the io.n_plus_one rule. It is stateless: the thresholds come with each call.
type nPlus struct{}

// Code returns "io.n_plus_one", the problem code of PRJ-04 §3.4 P-IO-03.
func (nPlus) Code() string { return "io.n_plus_one" }

// Needs lists the CPU profile, whose samples the rule shares by caller.
func (nPlus) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect applies R3 to the CPU profile of b. The database/sql samples must be above nplus_min_share of the profile; then, for the first
// user frame above the entry point of each sample, the share of the database samples that pass through it is taken. The entry point of
// the data-access package, which is the user frame right above the query (RFC-0007 §10.1, BE-F1-014), is never accused, and no frame
// above the first caller is taken (RFC-0007 §10.1, M1). A frame whose share is above nplus_share fires, with confidence low, and the note
// asks to check whether the call is inside a for loop.
// Example: 20 of 100 samples query the database (0,20, above 0,10) and 14 of those 20 pass through svc.ListOrders (0,70, above 0,60):
// the finding is on svc.ListOrders with confidence low; the entry point repo.GetItem, which 20 of 20 pass through, is not accused.
func (nPlus) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil, detector.NotEvaluable("cpu profile not collected")
	}
	gv := b.Meta().GoVersion
	sqlCat := matcher(catSQL, gv)
	minShare, share := t.Get(thNPlusMinShare), t.Get(thNPlusShare)

	idx, total, ok := cpuIndex(v)
	if !ok {
		return nil, detector.NotEvaluable("cpu profile has no cpu value")
	}
	var sqlTotal int64
	type passing struct {
		value int64
		loc   report.Location
		att   report.Attribution
	}
	through := map[analysis.Frame]*passing{}
	for _, s := range v.Match(sqlCat) {
		sqlTotal += s.Values[idx]
		// Match gives only samples with a database/sql frame, so firstSQL is never -1 here.
		first := firstSQL(s.Stack, gv)
		// Only the first user frame above the entry point is accused: the caller of the data-access function, where the loop is.
		// Frames further up carry the same share in a single path, and they are not the loop (RFC-0007 §10.1, 2026-11-26, M1).
		entry := entryAbove(s.Stack, first)
		if entry < 0 {
			continue
		}
		j := entryAbove(s.Stack, entry)
		if j < 0 {
			continue
		}
		f := s.Stack[j]
		p := through[f]
		if p == nil {
			loc, att, _ := analysis.StackSample{Stack: s.Stack, UserFrame: j}.Site()
			p = &passing{loc: loc, att: att}
			through[f] = p
		}
		p.value += s.Values[idx]
	}
	if total <= 0 || float64(sqlTotal)/float64(total) <= minShare {
		return nil, nil
	}
	sqlShare := float64(sqlTotal) / float64(total)

	var out []report.Finding
	for _, p := range through {
		ratio := float64(p.value) / float64(sqlTotal)
		if ratio <= share {
			continue
		}
		out = append(out, report.Finding{
			Code:        "io.n_plus_one",
			Severity:    report.SeverityLow,
			Confidence:  report.ConfidenceLow,
			Location:    p.loc,
			Attribution: p.att,
			Profile:     string(report.KindCPU),
			Evidence: []report.Evidence{
				{Metric: "sql_share", Value: ratio, Unit: "ratio", Threshold: share,
					Note: "check whether the call is inside a for loop"},
				{Metric: "sql_total_share", Value: sqlShare, Unit: "ratio", Threshold: minShare},
			},
			Runbook: "io-n-plus-one",
		})
	}
	slices.SortFunc(out, func(a, b report.Finding) int {
		return cmp.Or(cmp.Compare(a.Location.Function, b.Location.Function), cmp.Compare(a.Location.Line, b.Location.Line))
	})
	return out, nil
}

// cpuIndex returns the index of the cpu value of v and the total of that value in the profile, and false when v has no cpu value.
func cpuIndex(v *analysis.ProfileView) (int, int64, bool) {
	idx := -1
	for i, vt := range v.Values() {
		if vt.Name == valueCPU {
			idx = i
		}
	}
	if idx < 0 {
		return 0, 0, false
	}
	var total int64
	for _, s := range v.Match(func(analysis.StackSample) bool { return true }) {
		total += s.Values[idx]
	}
	return idx, total, true
}

// firstSQL returns the index of the first frame of the database/sql catalog from the leaf, or -1 when the stack has none.
func firstSQL(stack []analysis.Frame, goVersion string) int {
	m := matcher(catSQL, goVersion)
	for i := range stack {
		if m(analysis.StackSample{Stack: stack[i : i+1]}) {
			return i
		}
	}
	return -1
}

// entryAbove returns the index of the first user frame above the frame at first (toward the root), which is the entry point of the
// data-access package, or -1 when there is none.
func entryAbove(stack []analysis.Frame, first int) int {
	for j := first + 1; j < len(stack); j++ {
		if stack[j].Origin == report.OriginUser {
			return j
		}
	}
	return -1
}
