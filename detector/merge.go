// File merge.go fuses the findings that share a code and a location, and puts the list in report order
// (RFC-0003 §5 R9 and R10; ADR-0004 §2).

package detector

import (
	"sort"

	"github.com/fsvxavier/gopherscope/report"
)

// Merge fuses the findings with the same Code and Location into one finding (R9). The fused finding keeps
// the fields of the first finding of its group, takes the highest Severity and Confidence of the group, and
// has the evidence of every finding of the group in input order. The result is sorted by Severity, then
// Confidence (both descending), then the value of the first evidence (descending), then Code, Location.Function
// and Location.Line (ascending). Map iteration does not affect the order (R10). Merge does not change fs.
func Merge(fs []report.Finding) []report.Finding {
	type key struct {
		code string
		loc  report.Location
	}
	index := map[key]int{}
	out := make([]report.Finding, 0, len(fs))
	for _, f := range fs {
		k := key{f.Code, f.Location}
		i, seen := index[k]
		if !seen {
			f.Evidence = append([]report.Evidence(nil), f.Evidence...)
			index[k] = len(out)
			out = append(out, f)
			continue
		}
		g := &out[i]
		if f.Severity.Rank() > g.Severity.Rank() {
			g.Severity = f.Severity
		}
		if f.Confidence.Rank() > g.Confidence.Rank() {
			g.Confidence = f.Confidence
		}
		g.Evidence = append(g.Evidence, f.Evidence...)
	}
	sort.SliceStable(out, func(i, j int) bool { return before(out[i], out[j]) })
	return out
}

// before reports whether a comes before b in report order. Example: a high finding with confidence high
// comes before a high finding with confidence medium, and before a medium finding of any confidence.
func before(a, b report.Finding) bool {
	if ra, rb := a.Severity.Rank(), b.Severity.Rank(); ra != rb {
		return ra > rb
	}
	if ra, rb := a.Confidence.Rank(), b.Confidence.Rank(); ra != rb {
		return ra > rb
	}
	if va, vb := firstValue(a), firstValue(b); va != vb {
		return va > vb
	}
	if a.Code != b.Code {
		return a.Code < b.Code
	}
	if a.Location.Function != b.Location.Function {
		return a.Location.Function < b.Location.Function
	}
	return a.Location.Line < b.Location.Line
}

// firstValue returns the value of the first evidence of f, or 0 when f has no evidence.
func firstValue(f report.Finding) float64 {
	if len(f.Evidence) == 0 {
		return 0
	}
	return f.Evidence[0].Value
}
