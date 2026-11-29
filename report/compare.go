// File compare.go compares two reports (RFC-0010 §5 R8): it marks each finding of the head as new, worse or better, and
// lists the findings of the base that the head no longer has. The tolerance is an argument: the threshold
// report.compare_tolerance is declared by render/html, because detector imports report and report cannot import detector.

package report

import (
	"maps"
	"math"
	"slices"
)

// Diff summarizes a comparison: the count of each mark, the findings of the base that the head lost, and the profile
// kinds that the base has findings for but the head did not collect.
type Diff struct {
	// Base and Head are the session IDs of the two reports.
	Base, Head string
	// Counts has the number of findings of each mark; a mark with no finding is absent.
	Counts map[Mark]int
	// Resolved lists the findings of the base that the head does not have, in the order of the base.
	Resolved []Finding
	// MissingProfiles lists the kinds of profile the base has findings for and the head did not collect, so
	// those findings are not resolved: they were not measured.
	MissingProfiles []Kind
}

// Key identifies a problem across two sessions by its code, function and file, and never by its line: an edit that
// moves the line does not make the problem new (RFC-0010 §5 R8). Example: cpu.hot_path in pkg.Hot at pkg/hot.go is
// the same key at line 40 and at line 44.
func Key(f Finding) string {
	return f.Code + "\x00" + f.Location.Function + "\x00" + f.Location.File
}

// Compare marks the findings of head against base and returns the marked copy of head with its Diff (RFC-0010 §5 R8).
// The copy is deep: neither argument changes, so a stored report keeps its marks out. A finding is new when its Key is
// not in base; otherwise it is worse or better when its severity or the value of its first evidence moved past tol,
// the relative variation allowed before a mark (0.10 is 10%). A severity change prevails over the value. A nil base
// gives the copy of head with no mark and a nil Diff.
func Compare(base, head *Report, tol float64) (*Report, *Diff) {
	out := cloneReport(head)
	if base == nil {
		return out, nil
	}
	baseByKey := map[string]Finding{}
	for _, f := range base.Findings {
		if _, ok := baseByKey[Key(f)]; !ok {
			baseByKey[Key(f)] = f
		}
	}
	d := &Diff{Base: base.Session.ID, Head: head.Session.ID, Counts: map[Mark]int{}}
	headKeys := map[string]bool{}
	for i := range out.Findings {
		f := &out.Findings[i]
		headKeys[Key(*f)] = true
		if b, ok := baseByKey[Key(*f)]; ok {
			f.Compare = markOf(b, *f, tol)
		} else {
			f.Compare = MarkNew
		}
		if f.Compare != "" {
			d.Counts[f.Compare]++
		}
	}
	headKinds := map[Kind]bool{}
	for _, p := range head.Profiles {
		headKinds[p.Kind] = true
	}
	seen := map[string]bool{}
	for _, f := range base.Findings {
		k := Key(f)
		if headKeys[k] || seen[k] {
			continue
		}
		seen[k] = true
		if kind := Kind(f.Profile); !headKinds[kind] {
			if !slices.Contains(d.MissingProfiles, kind) {
				d.MissingProfiles = append(d.MissingProfiles, kind)
			}
			continue
		}
		d.Resolved = append(d.Resolved, cloneFinding(f))
		d.Counts[MarkResolved]++
	}
	return out, d
}

// markOf is the mark of head against base for a finding present in both. A severity change decides first (RFC-0010
// §5 R8); otherwise the first evidence of the head is compared with the evidence of the same metric in the base.
// The direction comes from the base: a value at or above its threshold is worse when it rises, a value below its
// threshold is worse when it falls (utilization of conc.low_parallelism falls to be worse).
func markOf(b, h Finding, tol float64) Mark {
	if h.Severity != b.Severity {
		if h.Severity.Rank() > b.Severity.Rank() {
			return MarkWorse
		}
		return MarkBetter
	}
	if len(h.Evidence) == 0 {
		return ""
	}
	var be *Evidence
	for i := range b.Evidence {
		if b.Evidence[i].Metric == h.Evidence[0].Metric {
			be = &b.Evidence[i]
			break
		}
	}
	if be == nil {
		return ""
	}
	rel := relChange(be.Value, h.Evidence[0].Value)
	higherIsWorse := be.Value >= be.Threshold
	switch {
	case math.Abs(rel) <= tol:
		return ""
	case (rel > 0) == higherIsWorse:
		return MarkWorse
	}
	return MarkBetter
}

// relChange is the relative variation from base to head. From a base of zero, any change is infinite, with the sign
// of the change, so it passes any tolerance.
func relChange(base, head float64) float64 {
	if base == 0 {
		if head == 0 {
			return 0
		}
		return math.Copysign(math.Inf(1), head)
	}
	return (head - base) / math.Abs(base)
}

// cloneReport copies r deeply, without going through JSON: the slices, maps and flame trees of the copy share no memory
// with r.
func cloneReport(r *Report) *Report {
	out := *r
	out.Session.Steps = slices.Clone(r.Session.Steps)
	out.Summary.Counts = maps.Clone(r.Summary.Counts)
	out.Findings = cloneFindings(r.Findings)
	out.Suppressed = cloneFindings(r.Suppressed)
	out.Profiles = cloneProfiles(r.Profiles)
	out.NotEvaluated = slices.Clone(r.NotEvaluated)
	out.Warnings = slices.Clone(r.Warnings)
	out.Thresholds = maps.Clone(r.Thresholds)
	return &out
}

// cloneFindings copies each finding of fs with cloneFinding and keeps a nil slice nil.
func cloneFindings(fs []Finding) []Finding {
	if fs == nil {
		return nil
	}
	out := make([]Finding, len(fs))
	for i := range fs {
		out[i] = cloneFinding(fs[i])
	}
	return out
}

// cloneFinding copies the slices of one finding: its evidence, its stack and its exemplars.
func cloneFinding(f Finding) Finding {
	f.Evidence = slices.Clone(f.Evidence)
	f.Stack = slices.Clone(f.Stack)
	f.Exemplars = slices.Clone(f.Exemplars)
	return f
}

// cloneProfiles copies the profile summaries, their sample types, totals, tops and flame trees.
func cloneProfiles(ps []ProfileSummary) []ProfileSummary {
	if ps == nil {
		return nil
	}
	out := make([]ProfileSummary, len(ps))
	for i, p := range ps {
		p.SampleTypes = slices.Clone(p.SampleTypes)
		p.Totals = maps.Clone(p.Totals)
		p.TopFlat = slices.Clone(p.TopFlat)
		p.TopCum = slices.Clone(p.TopCum)
		p.Flame = cloneFlame(p.Flame)
		out[i] = p
	}
	return out
}

// cloneFlame copies a flame tree node by node; a nil node is nil.
func cloneFlame(n *FlameNode) *FlameNode {
	if n == nil {
		return nil
	}
	c := *n
	c.Children = nil
	if n.Children != nil {
		c.Children = make([]*FlameNode, len(n.Children))
		for i, ch := range n.Children {
			c.Children[i] = cloneFlame(ch)
		}
	}
	return &c
}
