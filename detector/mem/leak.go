// File leak.go holds the mem.leak rule: the memory each allocation site still holds between two heap portraits (RFC-0005 §5 R1,
// §5 thresholds table; PRJ-04 §6 rule 2; ADR-0005 for the site; ADR-0013 for the thresholds).

package mem

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of mem.leak (RFC-0005 §5, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thMinGrowthBytes = "mem.leak_min_growth_bytes"
	thMinGrowthRatio = "mem.leak_min_growth_ratio"
	thCriticalRate   = "mem.leak_critical_bytes_per_hour"
)

// inuseSpace is the value of the heap profile that the rule reads: the bytes still held by the samples at the last completed GC.
const inuseSpace = "inuse_space"

// retainerRows is how many sites a single portrait lists as its evidence (RFC-0005 §5 R1, PRJ-04 §6 rule 2). It sets the size of
// the list, not a decision, so it is not a threshold.
const retainerRows = 5

// init declares the thresholds of the rule with their defaults and domains, the subtype catalogs, and registers the rule. It runs
// before any detector is used, as detector.Register requires.
func init() {
	detector.DeclareThreshold(thMinGrowthBytes, 8<<20, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thMinGrowthRatio, 0.20, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareThreshold(thCriticalRate, 1<<30, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	// shortcut: the names are the runtime's exact functions, not a prefix, because detector.SymbolEntry matches prefixes only by
	// package. A new map assignment function in a later Go version is added here (PRJ-12 §2 V9).
	detector.DeclareSymbols("mem.leak_map",
		detector.SymbolEntry{Exact: "runtime.mapassign"},
		detector.SymbolEntry{Exact: "runtime.mapassign_faststr"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast64"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast64ptr"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast32"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast32ptr"},
	)
	// The growslice wrappers call growslice and appear as the direct callee when not inlined (runtime/slice.go, Go 1.27).
	detector.DeclareSymbols("mem.leak_slice",
		detector.SymbolEntry{Exact: "runtime.growslice"},
		detector.SymbolEntry{Exact: "runtime.growsliceBuf"},
		detector.SymbolEntry{Exact: "runtime.growsliceBufNoAlias"},
		detector.SymbolEntry{Exact: "runtime.growsliceNoAlias"},
	)
	detector.Register(leak)
}

// leakRule is the mem.leak detector. It is stateless: the thresholds come with each call.
type leakRule struct{}

// leak is the registered instance of the rule.
var leak leakRule

// Code returns the problem code of the rule, mem.leak (PRJ-04 §3 P-MEM-01).
func (leakRule) Code() string { return "mem.leak" }

// Needs lists the heap profile, the only one the rule reads (RFC-0005 §3).
func (leakRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// Detect applies R1 to b. With two heap portraits it looks at each allocation site's growth between them. With one portrait it
// cannot say that anything leaks (PRJ-04 §6 rule 2), so it lists the largest retainers as a single info finding. Two portraits
// taken at the same instant have no rate, so the rule is not evaluable (detector.NotEvaluable). A process in warm-up gives its
// growth findings low confidence (RFC-0003 R11). It returns no error on a session without heap, because Run does not call it
// then.
func (leakRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	newest, ok := b.View(report.KindHeap)
	if !ok {
		return nil, nil
	}
	delta, paired := b.Delta(report.KindHeap)
	if !paired {
		return retainersFinding(newest, b.Meta().GoVersion)
	}
	span, _ := b.DeltaSpan(report.KindHeap)
	if span <= 0 {
		return nil, detector.NotEvaluable("zero interval between snapshots")
	}
	conf := report.ConfidenceMedium
	if b.Warmup() {
		conf = report.ConfidenceLow
	}
	return growthFindings(newest, delta, span, conf, b.Meta().GoVersion, t)
}

// siteKey identifies an allocation site of a view: the place the person opens and how it was charged (ADR-0005).
type siteKey struct {
	loc report.Location
	att report.Attribution
}

// keyOf returns the site key of a site row.
func keyOf(s analysis.SiteStat) siteKey { return siteKey{s.Location, s.Attribution} }

// sitesAt returns the sites of the delta and of the newest portrait, both with their inuse_space. The two errors are joined, so
// the caller checks one error for both views.
func sitesAt(delta, newest *analysis.ProfileView) ([]analysis.SiteStat, []analysis.SiteStat, error) {
	grown, errD := delta.ByUserFrame(inuseSpace, delta.Match(all))
	now, errN := newest.ByUserFrame(inuseSpace, newest.Match(all))
	return grown, now, errors.Join(errD, errN)
}

// all matches every sample; it selects the whole view in ByUserFrame.
func all(analysis.StackSample) bool { return true }

// growthFindings applies R1 to the sites of delta, the difference of the two portraits whose newest is newest and whose interval
// is span. A site fires when its growth is above the bytes limit and its ratio over the first portrait is above the ratio limit
// (both strict, RFC-0005 §5 R1). Its base is the newest value minus the growth, so a site that was empty before has no ratio and
// is judged by the bytes alone. The severity is critical when the growth kept at that rate passes the critical rate in one hour.
// conf is the confidence of each finding: medium, or low in warm-up.
// Example: 40 MiB grows to 52 MiB in 60 s, so growth = 12 MiB, ratio = 0.30 and 12 MiB per minute; with the defaults it fires
// as medium, and at 20 MiB in 60 s the hour projection of 1.2 GiB passes 1 GiB and it is critical.
func growthFindings(newest, delta *analysis.ProfileView, span time.Duration, conf report.Confidence, goVersion string, t detector.Thresholds) ([]report.Finding, error) {
	minBytes := t.Get(thMinGrowthBytes)
	minRatio := t.Get(thMinGrowthRatio)
	critical := t.Get(thCriticalRate)

	grown, now, err := sitesAt(delta, newest)
	if err != nil {
		return nil, err
	}
	nowAt := make(map[siteKey]int64, len(now))
	for _, s := range now {
		nowAt[keyOf(s)] = s.Value
	}
	subtypes := subtypeOf(delta, goVersion)

	var out []report.Finding
	for _, g := range grown {
		if g.Value <= 0 || float64(g.Value) <= minBytes {
			continue
		}
		key := keyOf(g)
		second := nowAt[key]
		first := second - g.Value
		var ratio float64
		if first > 0 {
			ratio = float64(g.Value) / float64(first)
			if ratio <= minRatio {
				continue
			}
		}
		sev := report.SeverityMedium
		perMinute := float64(g.Value) * float64(time.Minute) / float64(span)
		if float64(g.Value)*float64(time.Hour)/float64(span) > critical {
			sev = report.SeverityCritical
		}
		ev := []report.Evidence{
			{Metric: "inuse_growth", Value: float64(g.Value), Unit: "bytes", Threshold: minBytes, WindowNS: int64(span)},
		}
		if first > 0 {
			ev = append(ev, report.Evidence{Metric: "growth_ratio", Value: ratio, Unit: "ratio", Threshold: minRatio})
		}
		ev = append(ev,
			report.Evidence{Metric: "inuse_first", Value: float64(first), Unit: "bytes"},
			report.Evidence{Metric: "inuse_second", Value: float64(second), Unit: "bytes"},
			report.Evidence{Metric: "bytes_per_minute", Value: perMinute, Unit: "bytes"},
		)
		out = append(out, report.Finding{
			Code:        "mem.leak",
			Subtype:     subtypes[key],
			Severity:    sev,
			Confidence:  conf,
			Location:    g.Location,
			Attribution: g.Attribution,
			Profile:     string(report.KindHeap),
			Evidence:    ev,
		})
	}
	return out, nil
}

// retainersFinding is the single-portrait case of R1 (RFC-0005 §6, PRJ-04 §6 rule 2): at most one info finding, with the
// retainerRows sites that hold the most inuse_space as its evidence. It names no leak, because one moment cannot show growth.
func retainersFinding(v *analysis.ProfileView, goVersion string) ([]report.Finding, error) {
	sites, err := v.ByUserFrame(inuseSpace, v.Match(all))
	if err != nil {
		return nil, err
	}
	if len(sites) == 0 {
		return nil, nil
	}
	if len(sites) > retainerRows {
		sites = sites[:retainerRows]
	}
	ev := make([]report.Evidence, 0, len(sites))
	for _, s := range sites {
		ev = append(ev, report.Evidence{Metric: "inuse_retained", Value: float64(s.Value), Unit: "bytes"})
	}
	top := sites[0]
	return []report.Finding{{
		Code:        "mem.leak",
		Subtype:     "retainers",
		Severity:    report.SeverityInfo,
		Confidence:  report.ConfidenceLow,
		Location:    top.Location,
		Attribution: top.Attribution,
		Profile:     string(report.KindHeap),
		Evidence:    ev,
	}}, nil
}

// subtypeOf returns the subtype of each site of v: "map_growth" when a map assignment is called between the sample's leaf and the
// site frame, "slice_growth" when a slice growth is (RFC-0005 §5 R1 suggested subtypes). A site with neither has no subtype. The
// frames above the site are not read, so the callers of the site do not change its subtype.
func subtypeOf(v *analysis.ProfileView, goVersion string) map[siteKey]string {
	mapMatch := detector.Symbols("mem.leak_map").Matcher(goVersion)
	sliceMatch := detector.Symbols("mem.leak_slice").Matcher(goVersion)
	out := make(map[siteKey]string)
	for _, s := range v.Match(all) {
		loc, att, ok := s.Site()
		if !ok {
			continue
		}
		key := siteKey{loc, att}
		if _, done := out[key]; done {
			continue
		}
		prefix := analysis.StackSample{Stack: s.Stack[:siteIndex(s)]}
		switch {
		case mapMatch(prefix):
			out[key] = "map_growth"
		case sliceMatch(prefix):
			out[key] = "slice_growth"
		}
	}
	return out
}

// siteIndex returns the index of the frame that Site charges the sample to in its stack: the user frame, or else the first
// frame that is not runtime. It is called only for a sample that Site accepted, so that frame exists.
func siteIndex(s analysis.StackSample) int {
	if s.UserFrame >= 0 && s.UserFrame < len(s.Stack) {
		return s.UserFrame
	}
	i := 0
	for s.Stack[i].Origin == report.OriginRuntime {
		i++
	}
	return i
}

// Compile-time check that the rule implements the Detector contract (RFC-0003 §4.1).
var _ detector.Detector = leak
