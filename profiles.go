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

// profileSummaries returns one summary per kind of b, in the order of Kinds. Shortcut: the default value of DER-02 §4 is the last
// sample type of the profile; the owner's check of that rule is open.
func profileSummaries(b *analysis.Bundle) []report.ProfileSummary {
	var out []report.ProfileSummary
	for _, k := range b.Kinds() {
		v, ok := b.View(k)
		if !ok {
			continue
		}
		values := v.Values()
		p := report.ProfileSummary{Kind: k, Totals: make(map[string]int64)}
		for _, vt := range values {
			p.SampleTypes = append(p.SampleTypes, report.SampleType{Name: vt.Name, Unit: vt.Unit})
			if total, err := v.Total(vt.Name); err == nil {
				p.Totals[vt.Name] = total
			}
		}
		samples := v.Match(func(analysis.StackSample) bool { return true })
		p.Samples = int64(len(samples))
		p.Stacks = distinctStacks(samples)
		if len(values) > 0 {
			def := values[len(values)-1].Name
			if ratio, err := v.UserAttributedRatio(def); err == nil {
				p.UserAttributedRatio = report.Ratio(ratio)
			}
			p.TopFlat, _ = v.TopFlat(def, topN)
			p.TopCum, _ = v.TopCum(def, topN)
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
