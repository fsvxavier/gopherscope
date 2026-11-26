// File churn.go holds the mem.alloc_churn rule (RFC-0005 §5 R2): a site that allocates a large share of the window and keeps little of
// it, with the subtype the CPU profile gives to its allocations. It runs last in the order of R6, after the three rules of patterns.go.

package mem

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of mem.alloc_churn (RFC-0005 §5, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thChurnShare    = "mem.churn_share"
	thChurnRetained = "mem.churn_retained_ratio"
	thChurnMinBytes = "mem.churn_min_bytes"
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
	// 16 MiB is 14 times the 1,1 MB that the collector of the profile allocates in a 1 s window of a program that allocates nothing
	// (RFC-0005 §10.1, 2026-11-26).
	detector.DeclareThreshold(thChurnMinBytes, 16<<20, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareSymbols("mem.conv",
		detector.SymbolEntry{Exact: "runtime.slicebytetostring"},
		detector.SymbolEntry{Exact: "runtime.stringtoslicebyte"},
	)
	detector.Register(churn)
}

// Code returns mem.alloc_churn, the problem code of PRJ-04 §3 P-MEM-02.
func (churnRule) Code() string { return "mem.alloc_churn" }

// Needs lists the heap profile, the one the rule reads (RFC-0005 §3). The CPU profile of the bundle, when there is one, gives the subtype.
func (churnRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// Detect applies R2 to b. The share is the site's alloc_space over the total of the window, and the retained ratio is its inuse_space
// over its alloc_space. A site fires when the share is above mem.churn_share and the retained ratio is below mem.churn_retained_ratio
// (both strict, RFC-0005 §5 R2). The samples that the rules before it charge (R6) do not count. A window with less than
// mem.churn_min_bytes allocated is not evaluable: a small total makes any share large.
// Example: 150 MiB allocated of 1 GiB is a share of 0.146, and 3 MiB kept of it is a ratio of 0.02; with the defaults it fires, and with
// 60 MiB kept (0.40) it does not, because that is retention.
// The subtype is growslice or bytes_string_conv when the CPU profile puts at least mem.kind_min_cpu_samples samples of the site under
// that helper, and pool otherwise. Without a CPU profile the subtype is pool and the confidence is one level lower.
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
	minBytes := t.Get(thChurnMinBytes)
	if float64(total) < minBytes {
		return nil, detector.NotEvaluable(fmt.Sprintf("alloc volume %d bytes below mem.churn_min_bytes %g", total, minBytes))
	}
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
	shareLimit := t.Get(thChurnShare)
	retainedLimit := t.Get(thChurnRetained)
	minCPU := t.Get(thKindMinSamples)
	conf := report.ConfidenceHigh
	if !ch.cpu {
		conf = report.ConfidenceMedium
	}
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
		f := heapFinding("mem.alloc_churn", report.SeverityMedium, conf, allocSite{loc: s.Location, att: s.Attribution}, ev)
		f.Subtype = churnSubtype(ch.kinds[k], minCPU)
		out = append(out, f)
	}
	return out, nil
}

// churnSubtype names the subtype of a site from its CPU evidence (RFC-0005 §5 R2): growslice when the growth helper has enough samples,
// else bytes_string_conv when a conversion helper has them, else the generic pool.
func churnSubtype(k kinds, minCPU float64) string {
	switch {
	case enough(k.grow, minCPU):
		return "growslice"
	case enough(k.conv, minCPU):
		return "bytes_string_conv"
	default:
		return "pool"
	}
}

// Compile-time check that the rule implements the Detector contract (RFC-0003 §4.1).
var _ detector.Detector = churn
