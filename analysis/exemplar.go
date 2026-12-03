// File exemplar.go reads the pprof labels of the samples that give the exemplars of a finding: the trace or span identifiers that
// contributed most to its location (RFC-0014 §5 R10 to R13, ADR-0016). It never imports the OpenTelemetry API: a label is only text.

package analysis

import (
	"math"
	"sort"

	"github.com/fsvxavier/gopherscope/report"
)

// CarriesLabels reports whether the profile of kind k carries pprof labels, so its samples can be correlated with a trace: cpu,
// goroutine and goroutineleak (RFC-0014 §5 R11). The other kinds (heap, allocs, block, mutex, threadcreate, trace) do not.
func CarriesLabels(k report.Kind) bool {
	switch k {
	case report.KindCPU, report.KindGoroutine, report.KindGoroutineLeak:
		return true
	}
	return false
}

// Exemplars groups the samples whose stack has a frame of loc (the same function and line) by the value of the first key of keys that they
// carry, and returns the groups with a share of at least minShare, ordered by weight in decreasing order and then by value, at most max of
// them (RFC-0014 §5 R10, R13). The share of a group is its weight over the weight of all the samples at loc, labelled or not.
//
// shortcut: the weight of a sample is its last value (the nanoseconds for cpu, the count for goroutine), which is the default sample type
// of the profiles the Go runtime writes; the view does not keep the profile's default sample type. Upgrade: read DefaultSampleType.
//
// Example: 100 samples at loc, 60 with trace_id=aaa, 30 with trace_id=bbb and 10 without the label, one value each, give
// [{trace_id aaa 0.6 60} {trace_id bbb 0.3 30}] with max 5 and minShare 0.01.
func Exemplars(v *ProfileView, loc report.Location, keys []string, max int, minShare float64) []report.Exemplar {
	type group struct {
		label, value string
		weight       int64
		samples      int64
	}
	var total int64
	groups := map[[2]string]*group{}
	for _, s := range v.samples {
		if !atLocation(s, loc) {
			continue
		}
		w := weight(s)
		total += w
		for _, k := range keys {
			vals := s.Labels[k]
			if len(vals) == 0 {
				continue
			}
			id := [2]string{k, vals[0]}
			g := groups[id]
			if g == nil {
				g = &group{label: k, value: vals[0]}
				groups[id] = g
			}
			g.weight += w
			g.samples++
			break
		}
	}
	if total == 0 {
		return nil
	}
	var list []*group
	for _, g := range groups {
		if float64(g.weight)/float64(total) >= minShare {
			list = append(list, g)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		if list[i].label != list[j].label {
			return list[i].label < list[j].label
		}
		return list[i].value < list[j].value
	})
	if len(list) > max {
		list = list[:max]
	}
	out := make([]report.Exemplar, 0, len(list))
	for _, g := range list {
		share := math.Round(float64(g.weight)/float64(total)*10000) / 10000
		out = append(out, report.Exemplar{Label: g.label, Value: g.value, Share: report.Ratio(share), Samples: g.samples})
	}
	return out
}

// atLocation reports whether the stack of s has a frame of loc: the same function and the same line (RFC-0014 §5 R10).
func atLocation(s StackSample, loc report.Location) bool {
	for _, f := range s.Stack {
		if f.Function == loc.Function && f.Line == int64(loc.Line) {
			return true
		}
	}
	return false
}

// weight is the value a sample adds to its group: its last value, or 0 when it has none.
func weight(s StackSample) int64 {
	if len(s.Values) == 0 {
		return 0
	}
	return s.Values[len(s.Values)-1]
}
