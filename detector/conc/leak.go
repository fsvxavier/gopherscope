// File leak.go holds the conc.goroutine_leak rule: the goroutineleak profile of the runtime when the session has it (RFC-0006 §5 R1),
// and the growth of a goroutine group between two portraits (R2), fused by place (RFC-0003 §5 R9; ADR-0008).

package conc

import (
	"context"
	"fmt"
	"math"
	"path"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of conc.goroutine_leak (RFC-0006 §5 R1, R2, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thHighCount   = "conc.leak_high_count"
	thMinGrowth   = "conc.leak_min_growth"
	thMinCount    = "conc.leak_min_count"
	thSingleCount = "conc.leak_single_count"
)

// timerCatalog names the symbol catalog of the waits with a timer (RFC-0006 §5 R2, CMP-03). The stack shows the sleep and the timer
// methods, not a select case, so a select is not in it: a select with a timer case cannot be told from one without.
const timerCatalog = "conc.leak_timerwait"

// Values of the profiles that the rule reads: the goroutineleak count of the runtime, and the goroutine count of each group.
const (
	leakValue      = "goroutineleak"
	goroutineValue = "goroutine"
)

// noRuntimeNote is the note of the growth evidence when the goroutineleak profile is missing (ADR-0008 §7).
const noRuntimeNote = "runtime leak profile not available"

// init declares the thresholds of the rule with their defaults and domains, the timer catalog, and registers the rule. It runs before
// any detector is used, as detector.Register requires.
func init() {
	detector.DeclareThreshold(thHighCount, 100, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thMinGrowth, 50, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thMinCount, 100, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thSingleCount, 1000, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	// shortcut: the names are the runtime's exact functions, because detector.SymbolEntry matches prefixes by package only.
	detector.DeclareSymbols(timerCatalog,
		detector.SymbolEntry{Exact: "time.Sleep"},
		detector.SymbolEntry{Exact: "time.(*Ticker).Reset"},
		detector.SymbolEntry{Exact: "time.(*Ticker).Stop"},
		detector.SymbolEntry{Exact: "time.(*Timer).Reset"},
		detector.SymbolEntry{Exact: "time.(*Timer).Stop"},
	)
	detector.Register(leak)
}

// leakRule is the conc.goroutine_leak detector. It is stateless: the thresholds come with each call.
type leakRule struct{}

// leak is the registered instance of the rule.
var leak leakRule

// Code returns the problem code of the rule, conc.goroutine_leak (PRJ-04 §3 P-CON-01).
func (leakRule) Code() string { return "conc.goroutine_leak" }

// Needs lists the goroutine profile only. The goroutineleak profile is optional: its presence is tested on the Bundle, so a runtime
// without the experiment still runs the growth source (ADR-0008 §5).
func (leakRule) Needs() []report.Kind { return []report.Kind{report.KindGoroutine} }

// Detect applies R1 and R2 to b and fuses their findings by place (R9). It returns no error: a session without the goroutineleak
// profile still gets the growth source, and a session without goroutine profiles is not run (Run lists it as not collected).
func (leakRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	rt := fromRuntime(b, t)
	// The growth goes first: a fused finding keeps the first finding's evidence order, and the catalog text reads its first evidence.
	fs := append(withoutSingleAtRuntime(fromGrowth(b, t), rt), rt...)
	return detector.Merge(fs), nil
}

// withoutSingleAtRuntime drops the one-portrait findings whose place the goroutineleak profile also gives: the runtime proof replaces
// the reading of one portrait there (RFC-0006 §10.1, 2026-11-26, review M1 of PR #24). A pair finding at that place is kept, to be fused.
func withoutSingleAtRuntime(growth, rt []report.Finding) []report.Finding {
	at := make(map[report.Location]bool, len(rt))
	for _, f := range rt {
		at[f.Location] = true
	}
	var out []report.Finding
	for _, f := range growth {
		if f.Subtype == "single" && at[f.Location] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// all matches every sample; it selects the whole view in ByUserFrame.
func all(analysis.StackSample) bool { return true }

// fromRuntime applies R1 to the goroutineleak profile of b: each user site becomes one finding with confidence high, the count of
// leaked goroutines as evidence, and severity high above leak_high_count. The evidence carries the creator of the goroutine of the same
// place, when the dump has it. It returns nothing when the session has no goroutineleak profile (T8).
// Example: 101 goroutines blocked in a send on q.go:12 give high severity, and 100 give medium, with the defaults.
func fromRuntime(b *analysis.Bundle, t detector.Thresholds) []report.Finding {
	v, ok := b.View(report.KindGoroutineLeak)
	if !ok {
		return nil
	}
	// shortcut: ByUserFrame fails only for a view without the value name, which Load never gives a goroutineleak view (its kind is inferred
	// from that value); a declared kind on another profile would be left out here.
	sites, err := v.ByUserFrame(leakValue, v.Match(all))
	if err != nil {
		return nil
	}
	high := t.Get(thHighCount)
	created := createdBy(b)
	out := make([]report.Finding, 0, len(sites))
	for _, s := range sites {
		sev := report.SeverityMedium
		if float64(s.Value) > high {
			sev = report.SeverityHigh
		}
		ev := report.Evidence{Metric: "leaked_goroutines", Value: float64(s.Value), Unit: "count"}
		ev.Note = created[placeOf(s.Location)]
		out = append(out, report.Finding{
			Code:        "conc.goroutine_leak",
			Subtype:     "runtime",
			Severity:    sev,
			Confidence:  report.ConfidenceHigh,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindGoroutineLeak),
			Evidence:    []report.Evidence{ev},
		})
	}
	return out
}

// place identifies the line of a frame: its function and its line. It is how R1 and the dump find the same goroutine.
type place struct {
	function string
	line     int
}

// placeOf returns the place of a location.
func placeOf(l report.Location) place { return place{l.Function, l.Line} }

// createdBy maps each place of the dump to the note "created by <function> (<file>:<line>)" of the goroutine that has a frame there.
// It is empty when b has no dump, and the note of a place is the first one found.
func createdBy(b *analysis.Bundle) map[place]string {
	out := map[place]string{}
	d, ok := b.Dump()
	if !ok {
		return out
	}
	for _, g := range d.Goroutines {
		if g.CreatedBy == nil {
			continue
		}
		note := fmt.Sprintf("created by %s (%s:%d)", g.CreatedBy.Function, path.Base(g.CreatedBy.File), g.CreatedBy.Line)
		for _, f := range g.Stack {
			k := place{f.Function, int(f.Line)}
			if _, seen := out[k]; !seen {
				out[k] = note
			}
		}
	}
	return out
}

// fromGrowth applies R2 to b. With the pair of goroutine portraits, each user site whose count grows by more than leak_min_growth and
// ends above leak_min_count is a finding with confidence medium. Without a pair, a site above leak_single_count is a finding with
// confidence low (one portrait never says growth). A site parked in a timer wait is low in both cases (CMP-03). Without the
// goroutineleak profile, each growth evidence carries noRuntimeNote (ADR-0008 §7).
// Example: a site that grows from 80 to 200 goroutines gives growth 120 > 50 and a final count 200 > 100, so it fires as medium.
func fromGrowth(b *analysis.Bundle, t detector.Thresholds) []report.Finding {
	cur, ok := b.View(report.KindGoroutine)
	if !ok {
		return nil
	}
	// shortcut: as in fromRuntime, ByUserFrame fails only for a view without the value name, which a goroutine view always has.
	now, err := cur.ByUserFrame(goroutineValue, cur.Match(all))
	if err != nil {
		return nil
	}
	timer := detector.Symbols(timerCatalog).Matcher(b.Meta().GoVersion)
	note := ""
	if _, ok := b.View(report.KindGoroutineLeak); !ok {
		note = noRuntimeNote
	}
	delta, paired := b.Delta(report.KindGoroutine)
	if !paired {
		return singleFindings(now, t, note)
	}
	span, _ := b.DeltaSpan(report.KindGoroutine)
	// The delta has the sample types of cur, whose goroutine value ByUserFrame read above, so this call cannot fail.
	grown, _ := delta.ByUserFrame(goroutineValue, delta.Match(all))
	nowAt := make(map[siteKey]int64, len(now))
	for _, s := range now {
		nowAt[siteKey{s.Location, s.Attribution}] = s.Value
	}
	minGrowth := t.Get(thMinGrowth)
	minCount := t.Get(thMinCount)
	var out []report.Finding
	for _, g := range grown {
		second := nowAt[siteKey{g.Location, g.Attribution}]
		first := second - g.Value
		if float64(g.Value) <= minGrowth || float64(second) <= minCount {
			continue
		}
		conf := report.ConfidenceMedium
		if inTimerWait(cur, g.Location, timer) {
			conf = report.ConfidenceLow
		}
		out = append(out, report.Finding{
			Code:        "conc.goroutine_leak",
			Severity:    report.SeverityMedium,
			Confidence:  conf,
			Location:    g.Location,
			Attribution: g.Attribution,
			Profile:     string(report.KindGoroutine),
			// The growth comes first: the catalog text reads its first evidence as the primary value ("N goroutines a mais").
			Evidence: []report.Evidence{
				{Metric: "growth", Value: float64(g.Value), Unit: "count", Threshold: minGrowth, WindowNS: int64(span), Note: note},
				{Metric: "goroutines_first", Value: float64(first), Unit: "count"},
				{Metric: "goroutines_second", Value: float64(second), Unit: "count"},
			},
		})
	}
	return out
}

// singleFindings is the no-pair case of R2: each site of now above leak_single_count is a finding with confidence low and severity
// info, as mem.leak gives a single portrait (PRJ-04 §6 rule 2): one moment shows no growth, so it names no problem of size. The count
// is the first evidence, which the catalog reads as the primary value; the subtype "single" selects text that does not speak of growth.
func singleFindings(now []analysis.SiteStat, t detector.Thresholds, note string) []report.Finding {
	limit := t.Get(thSingleCount)
	var out []report.Finding
	for _, s := range now {
		if float64(s.Value) <= limit {
			continue
		}
		out = append(out, report.Finding{
			Code:        "conc.goroutine_leak",
			Subtype:     "single",
			Severity:    report.SeverityInfo,
			Confidence:  report.ConfidenceLow,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindGoroutine),
			Evidence: []report.Evidence{
				{Metric: "goroutines", Value: float64(s.Value), Unit: "count", Threshold: limit, Note: note},
			},
		})
	}
	return out
}

// siteKey identifies the site of a goroutine group: the place the person opens and how it was charged (ADR-0005).
type siteKey struct {
	loc report.Location
	att report.Attribution
}

// inTimerWait reports whether the site loc of view v is parked in a timer wait: a sample of that site whose frames above the user
// frame match the timer catalog.
func inTimerWait(v *analysis.ProfileView, loc report.Location, timer analysis.Matcher) bool {
	for _, s := range v.Match(all) {
		l, _, ok := s.Site()
		if !ok || l != loc || s.UserFrame < 0 {
			continue
		}
		if timer(analysis.StackSample{Stack: s.Stack[:s.UserFrame]}) {
			return true
		}
	}
	return false
}

// Compile-time check that the rule implements the Detector contract (RFC-0003 §4.1).
var _ detector.Detector = leak
