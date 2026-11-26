// File churn.go holds the mem.alloc_churn rule (RFC-0005 §5 R2): a site that allocates a large share of the window and keeps little of
// it, with the subtype the runtime frames of its samples give. It runs last in the order of R6, after the three rules of patterns.go.

package mem

import (
	"context"
	"errors"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of mem.alloc_churn (RFC-0005 §5, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thChurnShare    = "mem.churn_share"
	thChurnRetained = "mem.churn_retained_ratio"
)

// churnRule is the mem.alloc_churn detector. It is stateless: the thresholds come with each call.
type churnRule struct{}

// churn is the registered instance of the rule.
var churn churnRule

// init declares the thresholds and the catalog of the conversions, and registers the rule. mem.leak_slice, which holds runtime.growslice,
// is declared by leak.go and read here for the growslice subtype.
func init() {
	detector.DeclareThreshold(thChurnShare, 0.10, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareThreshold(thChurnRetained, 0.05, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareSymbols("mem.conv",
		detector.SymbolEntry{Exact: "runtime.slicebytetostring"},
		detector.SymbolEntry{Exact: "runtime.stringtoslicebyte"},
	)
	detector.Register(churn)
}

// Code returns mem.alloc_churn, the problem code of PRJ-04 §3 P-MEM-02.
func (churnRule) Code() string { return "mem.alloc_churn" }

// Needs lists the heap profile, the one the rule reads (RFC-0005 §3).
func (churnRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// subtype ranks of a site, from the least specific to the most: the subtypes of R2 are the generic pool, a conversion between string
// and []byte, and growslice. A site takes the highest rank among its samples.
const (
	rankPool = iota
	rankConv
	rankGrow
)

// Detect applies R2 to b. The share is the site's alloc_space over the total of the window, and the retained ratio is its inuse_space
// over its alloc_space. A site fires when the share is above mem.churn_share and the retained ratio is below mem.churn_retained_ratio
// (both strict, RFC-0005 §5 R2). The samples that the rules before it charge (R6) do not count.
// Example: 150 MiB allocated of 1 GiB is a share of 0.146, and 3 MiB kept of it is a ratio of 0.02; with the defaults it fires, and with
// 60 MiB kept (0.40) it does not, because that is retention.
func (churnRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, span, paired, err := window(b)
	if err != nil || v == nil {
		return nil, err
	}
	total, err := v.Total("alloc_space")
	if err != nil {
		return nil, err
	}
	if total <= 0 {
		return nil, detector.NotEvaluable("no alloc_space in the window")
	}
	gv := b.Meta().GoVersion
	ch, err := runChain(b, t)
	if err != nil || ch == nil {
		return nil, err
	}
	open := func(s analysis.StackSample) bool { return !ch.charged(s) }
	allocs, errA := v.ByUserFrame("alloc_space", v.Match(open))
	inuse, errI := v.ByUserFrame("inuse_space", v.Match(open))
	if err := errors.Join(errA, errI); err != nil {
		return nil, err
	}
	kept := make(map[siteKey]int64, len(inuse))
	for _, s := range inuse {
		kept[siteKey{s.Location, s.Attribution}] = s.Value
	}
	subtypes := churnRanks(v, open, gv)
	shareLimit := t.Get(thChurnShare)
	retainedLimit := t.Get(thChurnRetained)
	var out []report.Finding
	for _, s := range allocs {
		if s.Value <= 0 {
			continue
		}
		k := siteKey{s.Location, s.Attribution}
		share := float64(s.Value) / float64(total)
		if share <= shareLimit {
			continue
		}
		ratio := math.Max(float64(kept[k]), 0) / float64(s.Value)
		if ratio >= retainedLimit {
			continue
		}
		primary := report.Evidence{Metric: "alloc_space", Value: float64(s.Value), Unit: "bytes", Threshold: shareLimit * float64(total), WindowNS: span}
		if !paired {
			primary.Note = "since process start"
		}
		ev := []report.Evidence{
			primary,
			{Metric: "alloc_share", Value: share, Unit: "ratio", Threshold: shareLimit},
			{Metric: "retained_ratio", Value: ratio, Unit: "ratio", Threshold: retainedLimit},
		}
		out = append(out, heapFinding("mem.alloc_churn", report.SeverityMedium, report.ConfidenceHigh, allocSite{loc: s.Location, att: s.Attribution}, ev))
		out[len(out)-1].Subtype = churnSubtype(subtypes[k])
	}
	return out, nil
}

// churnRanks returns the rank of each site of v among the samples that open selects. growslice is read from the frames above the site
// (the frames between the leaf and the site), so the callers of the site do not change its subtype.
func churnRanks(v *analysis.ProfileView, open analysis.Matcher, gv string) map[siteKey]int {
	grow := detector.Symbols("mem.leak_slice").Matcher(gv)
	conv := detector.Symbols("mem.conv").Matcher(gv)
	rank := map[siteKey]int{}
	for _, s := range v.Match(open) {
		k, ok := siteOf(s)
		if !ok {
			continue
		}
		prefix := analysis.StackSample{Stack: s.Stack[:siteIndex(s)]}
		switch {
		case grow(prefix):
			rank[k] = max(rank[k], rankGrow)
		case conv(prefix):
			rank[k] = max(rank[k], rankConv)
		}
	}
	return rank
}

// churnSubtype names the subtype of a rank: growslice, bytes_string_conv, or pool for the generic case (RFC-0005 §5 R2).
func churnSubtype(rank int) string {
	switch rank {
	case rankGrow:
		return "growslice"
	case rankConv:
		return "bytes_string_conv"
	default:
		return "pool"
	}
}

// Compile-time check that the rule implements the Detector contract (RFC-0003 §4.1).
var _ detector.Detector = churn
