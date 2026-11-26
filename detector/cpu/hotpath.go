// File hotpath.go holds the rule cpu.hot_path (RFC-0004 §5 R1), the not-evaluated error of an idle profile (§3, §10.1), the claims that category rules
// record so that cpu.hot_path skips their samples (RFC-0004 §5 R7), and the catalogs and thresholds that the cpu rules share.

package cpu

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// valueName is the name of the value of a cpu profile, in nanoseconds (RFC-0004 §3).
const valueName = "cpu"

// ratio is the domain of a fraction: 0 to 1, both inclusive (ADR-0013 §1).
var ratio = detector.Domain{Min: 0, Max: 1}

// nonNegative is the domain of a threshold with no upper bound.
var nonNegative = detector.Domain{Min: 0, Max: math.Inf(1)}

func init() {
	// The defaults are those of the table of RFC-0004 §5, and cpu.hot_high_share, cpu.busy_max_depth and cpu.busy_max_stacks
	// are the ones registered in RFC-0004 §10.1 (2026-11-26).
	detector.DeclareThreshold("cpu.min_cpu_total", 1e9, "nanoseconds", nonNegative)
	detector.DeclareThreshold("cpu.hot_flat_share", 0.15, "ratio", ratio)
	detector.DeclareThreshold("cpu.hot_cum_share", 0.30, "ratio", ratio)
	detector.DeclareThreshold("cpu.hot_high_share", 0.40, "ratio", ratio)
	detector.DeclareThreshold("cpu.busy_core_fraction", 0.9, "ratio", nonNegative)
	detector.DeclareThreshold("cpu.busy_max_depth", 4, "count", nonNegative)
	detector.DeclareThreshold("cpu.busy_max_stacks", 3, "count", detector.Domain{Min: 1, Max: math.Inf(1)})

	// lowlevel is the runtime work of a data structure (R1): memmove, map access and assignment, hashing and comparison.
	// Go 1.24 moved the maps to internal/runtime/maps, so that package is matched whole; the runtime.map* names are
	// listed one by one because a SymbolEntry matches a name in full or a package, never a name prefix.
	detector.DeclareSymbols("lowlevel",
		detector.SymbolEntry{Exact: "runtime.memmove"},
		detector.SymbolEntry{Exact: "runtime.mapaccess1"}, detector.SymbolEntry{Exact: "runtime.mapaccess1_fast32"},
		detector.SymbolEntry{Exact: "runtime.mapaccess1_fast64"}, detector.SymbolEntry{Exact: "runtime.mapaccess1_faststr"},
		detector.SymbolEntry{Exact: "runtime.mapaccess1_fat"}, detector.SymbolEntry{Exact: "runtime.mapaccess2"},
		detector.SymbolEntry{Exact: "runtime.mapaccess2_fast32"}, detector.SymbolEntry{Exact: "runtime.mapaccess2_fast64"},
		detector.SymbolEntry{Exact: "runtime.mapaccess2_faststr"}, detector.SymbolEntry{Exact: "runtime.mapaccess2_fat"},
		detector.SymbolEntry{Exact: "runtime.mapassign"}, detector.SymbolEntry{Exact: "runtime.mapassign_fast32"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast32ptr"}, detector.SymbolEntry{Exact: "runtime.mapassign_fast64"},
		detector.SymbolEntry{Exact: "runtime.mapassign_fast64ptr"}, detector.SymbolEntry{Exact: "runtime.mapassign_faststr"},
		detector.SymbolEntry{PkgPrefix: "internal/runtime/maps"},
		detector.SymbolEntry{Exact: "runtime.memhash"}, detector.SymbolEntry{Exact: "runtime.memhash64"},
		detector.SymbolEntry{Exact: "runtime.strhash"}, detector.SymbolEntry{Exact: "runtime.interhash"},
		detector.SymbolEntry{Exact: "runtime.nilinterhash"},
		detector.SymbolEntry{Exact: "runtime.memequal"}, detector.SymbolEntry{Exact: "runtime.memequal64"},
		detector.SymbolEntry{Exact: "runtime.strequal"}, detector.SymbolEntry{Exact: "runtime.efaceeq"},
		detector.SymbolEntry{Exact: "runtime.ifaceeq"},
	)

	// wait is the set of functions where a goroutine parks or sleeps (R6): a sample that passes through one is not a busy loop.
	detector.DeclareSymbols("wait",
		detector.SymbolEntry{Exact: "runtime.gopark"}, detector.SymbolEntry{Exact: "runtime.goparkunlock"},
		detector.SymbolEntry{Exact: "runtime.chanrecv"}, detector.SymbolEntry{Exact: "runtime.chanrecv1"},
		detector.SymbolEntry{Exact: "runtime.chanrecv2"}, detector.SymbolEntry{Exact: "runtime.chansend"},
		detector.SymbolEntry{Exact: "runtime.chansend1"}, detector.SymbolEntry{Exact: "runtime.selectgo"},
		detector.SymbolEntry{Exact: "runtime.semacquire1"}, detector.SymbolEntry{Exact: "runtime.notetsleepg"},
		detector.SymbolEntry{Exact: "runtime.netpollblock"}, detector.SymbolEntry{Exact: "runtime.timeSleep"},
		detector.SymbolEntry{Exact: "time.Sleep"}, detector.SymbolEntry{Exact: "internal/poll.runtime_pollWait"},
	)

	detector.Register(hotPath{})
	detector.Register(busyLoop{})
}

// claims are the samples of one view that a category rule has already charged, by their index in the profile order.
// The category rules of BE-F1-006 fill them; cpu.hot_path and cpu.busy_loop skip them (RFC-0004 §5 R7).
type claims struct {
	taken map[int]bool
}

// mark records that the sample at index i of the view is charged to a category rule.
func (c *claims) mark(i int) { c.taken[i] = true }

// has reports whether the sample at index i was charged. A nil claims has none.
func (c *claims) has(i int) bool { return c != nil && c.taken[i] }

// claimsMu guards claimsOf, which is read and written by the rules of one session, possibly from several goroutines.
var claimsMu sync.Mutex

// claimsOf holds the claims of each bundle.
// shortcut: the entries stay until the bundle is garbage, which only happens after this map is cleared; BE-F1-006 moves the
// record into analysis.Bundle, so that a finished session releases it.
var claimsOf = map[*analysis.Bundle]*claims{}

// claim returns the claims of b, creating them when there are none. Only the category rules call it, to mark the samples they
// charge, so a run that claims nothing stores nothing.
func claim(b *analysis.Bundle) *claims {
	claimsMu.Lock()
	defer claimsMu.Unlock()
	c := claimsOf[b]
	if c == nil {
		c = &claims{taken: map[int]bool{}}
		claimsOf[b] = c
	}
	return c
}

// release drops the claims of b. cpu.busy_loop calls it before it reads the samples, so each Run starts from no claims and a second
// Run over the same bundle gives the same findings as the first.
func release(b *analysis.Bundle) {
	claimsMu.Lock()
	defer claimsMu.Unlock()
	delete(claimsOf, b)
}

// claimed returns the claims of b without creating them, so it is nil when no category rule charged a sample of b.
func claimed(b *analysis.Bundle) *claims {
	claimsMu.Lock()
	defer claimsMu.Unlock()
	return claimsOf[b]
}

// indexed is a sample with its index in the profile order, which is the index that claims use.
type indexed struct {
	idx int
	s   analysis.StackSample
}

// sampled returns the samples of the view of b that no category rule has charged, in the order of the profile, each with its
// index. Match keeps the order, so the position in the call is the index of the sample.
func sampled(v *analysis.ProfileView, b *analysis.Bundle) []indexed {
	taken := claimed(b)
	var out []indexed
	i := -1
	v.Match(func(s analysis.StackSample) bool {
		i++
		if !taken.has(i) {
			out = append(out, indexed{idx: i, s: s})
		}
		return false
	})
	return out
}

// samplesOf returns the samples of group without their indexes, for the aggregations of the view.
func samplesOf(group []indexed) []analysis.StackSample {
	out := make([]analysis.StackSample, len(group))
	for i, x := range group {
		out[i] = x.s
	}
	return out
}

// leafGroups groups the samples whose leaf frame is a user function by the name of that function, the flat sum of the rules
// of R1 and R6. The keys are returned sorted, so the findings do not depend on map order (RFC-0003 §5 R10).
func leafGroups(samples []indexed) (keys []string, groups map[string][]indexed) {
	groups = map[string][]indexed{}
	for _, x := range samples {
		if len(x.s.Stack) > 0 && x.s.Stack[0].Origin == report.OriginUser {
			groups[x.s.Stack[0].Function] = append(groups[x.s.Stack[0].Function], x)
		}
	}
	return slices.Sorted(maps.Keys(groups)), groups
}

// idleError is the not-evaluated error of a profile whose total T is below cpu.min_cpu_total (RFC-0004 §3, §10.1 of 2026-11-26).
// Both cpu rules return it, so Run lists them in notEvaluated with the reason: the total and the minimum, as durations.
func idleError(total int64, t detector.Thresholds) error {
	return detector.NotEvaluable(fmt.Sprintf("idle: cpu total %v below %v",
		time.Duration(total), time.Duration(t.Get("cpu.min_cpu_total"))))
}

// hotPath is the rule cpu.hot_path (RFC-0004 §5 R1). It implements detector.Detector.
type hotPath struct{}

// Code returns "cpu.hot_path", the problem code of PRJ-04 §3.1.
func (hotPath) Code() string { return "cpu.hot_path" }

// Needs lists the cpu profile, the only one the rule reads.
func (hotPath) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect applies R1 to the cpu profile of b. When the total T of the profile is below cpu.min_cpu_total (1 s by default), it
// returns no finding and the not-evaluated error of idleError, because there are too few samples to tell a hot path from
// noise (RFC-0004 §3, T8, as amended in §10.1 of 2026-11-26). Otherwise it reports:
//
//   - the flat rule: a user function whose own time, flat, is more than cpu.hot_flat_share (15 %) of T. The location is the
//     line of that function with the most value. Example: a function with 2.0 s of 10.0 s of T has a flat share of 0.20, above
//     0.15, so it is medium; above cpu.hot_high_share (40 %) it is high.
//   - the cum rule (subtype data_structure): a user location whose samples fall in low-level runtime work (map access, hashing,
//     memmove, RFC-0004 §5 R1) with a share of T above cpu.hot_cum_share (30 %). Example: 3.5 s of 10.0 s in map access
//     called from one line gives 0.35, above 0.30. Only the low-level share counts, so a function that spends its time in
//     encoding/json, which is not low-level, is not reported by this part.
//
// The samples charged by a category rule (claims, R7) are left out. Detect returns an error when the profile has no value cpu.
func (hotPath) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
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
	windowNS := int64(b.Meta().Window)
	samples := sampled(v, b)
	var out []report.Finding

	keys, groups := leafGroups(samples)
	for _, fn := range keys {
		sites, _ := v.ByUserFrame(valueName, samplesOf(groups[fn])) // cannot fail: Total has already found the value
		var flat int64
		for _, st := range sites {
			flat += st.Value
		}
		share := float64(flat) / float64(total)
		if share > t.Get("cpu.hot_flat_share") {
			out = append(out, hotFinding(sites[0].Location, "", severity(share, t), "flat_share", share, t.Get("cpu.hot_flat_share"), windowNS))
		}
	}

	low := detector.Symbols("lowlevel").Matcher(b.Meta().GoVersion)
	var lowSamples []analysis.StackSample
	for _, x := range samples {
		if len(x.s.Stack) > 0 && low(analysis.StackSample{Stack: x.s.Stack[:1]}) {
			lowSamples = append(lowSamples, x.s)
		}
	}
	sites, _ := v.ByUserFrame(valueName, lowSamples) // cannot fail: Total has already found the value
	for _, st := range sites {
		if st.Attribution != report.AttributionUser {
			continue
		}
		share := float64(st.Value) / float64(total)
		if share > t.Get("cpu.hot_cum_share") {
			out = append(out, hotFinding(st.Location, "data_structure", severity(share, t), "cum_share", share, t.Get("cpu.hot_cum_share"), windowNS))
		}
	}
	return out, nil
}

// severity grades a share of T: high above cpu.hot_high_share, medium otherwise (RFC-0004 §5 R1).
func severity(share float64, t detector.Thresholds) report.Severity {
	if share > t.Get("cpu.hot_high_share") {
		return report.SeverityHigh
	}
	return report.SeverityMedium
}

// hotFinding builds a cpu.hot_path finding at loc with one evidence: the share, its metric, the threshold it passed and the window.
// Attribution is user, because loc is always a user frame (R1). The texts are filled later by report.Localize (RFC-0015).
func hotFinding(loc report.Location, subtype string, sev report.Severity, metric string, share, threshold float64, windowNS int64) report.Finding {
	return report.Finding{
		Code:        "cpu.hot_path",
		Subtype:     subtype,
		Severity:    sev,
		Confidence:  report.ConfidenceHigh,
		Location:    loc,
		Attribution: report.AttributionUser,
		Profile:     string(report.KindCPU),
		Evidence:    []report.Evidence{{Metric: metric, Value: share, Unit: "ratio", Threshold: threshold, WindowNS: windowNS}},
	}
}
