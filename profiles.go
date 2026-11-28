// File profiles.go builds the per-profile summaries of the report (DER-02 §4) from the analysis: the totals, the counts, the user
// ratio and the top functions of each kind of the bundle. The summaries describe the portraits; a delta is not summarized here.

package gopherscope

import (
	"strings"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// topN is the number of functions of top_flat and top_cum (DER-02 §4).
const topN = 20

// flameMaxDepth is the number of frames a stack keeps in the flame tree (RFC-0010 §5 R4); the render limit html.flame_max_depth
// can lower it, not raise it.
const flameMaxDepth = 64

// profileSummaries returns one summary per kind of b, in the order of Kinds. Shortcut: the default value of DER-02 §4 is the last
// sample type of the profile; the owner's check of that rule is open.
func profileSummaries(b *analysis.Bundle) []report.ProfileSummary {
	var out []report.ProfileSummary
	for _, k := range b.Kinds() {
		// Kinds lists only the kinds that have a view, so View finds each one.
		v, _ := b.View(k)
		values := v.Values()
		p := report.ProfileSummary{Kind: k, Totals: make(map[string]int64)}
		// The names below come from the view itself, so the errors of Total, UserAttributedRatio, TopFlat and TopCum cannot happen
		// for them; the results are taken without the check.
		for _, vt := range values {
			p.SampleTypes = append(p.SampleTypes, report.SampleType{Name: vt.Name, Unit: vt.Unit})
			total, _ := v.Total(vt.Name)
			p.Totals[vt.Name] = total
		}
		samples := v.Match(func(analysis.StackSample) bool { return true })
		p.Samples = int64(len(samples))
		p.Stacks = distinctStacks(samples)
		if len(values) > 0 {
			def := values[len(values)-1].Name
			ratio, _ := v.UserAttributedRatio(def)
			p.UserAttributedRatio = report.Ratio(ratio)
			p.TopFlat, _ = v.TopFlat(def, topN)
			p.TopCum, _ = v.TopCum(def, topN)
			p.Flame = analysis.BuildFlame(v, flameMaxDepth)
		}
		out = append(out, p)
	}
	return out
}

// distinctStacks counts the different stacks of samples, by their function names from the leaf.
func distinctStacks(samples []analysis.StackSample) int64 {
	seen := make(map[string]bool, len(samples))
	for _, s := range samples {
		names := make([]string, len(s.Stack))
		for i, f := range s.Stack {
			names[i] = f.Function
		}
		seen[strings.Join(names, ";")] = true
	}
	return int64(len(seen))
}
