// File stuck.go holds the conc.deadlock rule: the share of application goroutines that wait on a synchronization for at least a minimum
// of minutes in the goroutine dump (RFC-0006 §5 R3, ADR-0013). It also holds the frame helpers that the thread rule shares.

package conc

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of conc.deadlock (RFC-0006 §5 R3, ADR-0013 §2). Their defaults are declared in init, next to the rule.
const (
	thStuckMinutes    = "conc.stuck_min_minutes"
	thStuckFraction   = "conc.stuck_fraction"
	thStuckGroupCount = "conc.stuck_group_count"
)

// criticalFraction is the share of stuck goroutines above which the finding is critical (RFC-0006 §5 R3).
const criticalFraction = 0.9

// maxListed is how many groups the evidence lists; the longest waits come first, so the one the report points at is always listed.
const maxListed = 5

// libraryModule is the module path of gopherscope. Its frames are the library's own, which R3 leaves out of the count (RFC-0006 §5 R3).
const libraryModule = "github.com/fsvxavier/gopherscope/"

// sampleProgs is the package of the sample programs, under the module. They are application code for this check, not the library.
const sampleProgs = libraryModule + "internal/testprog/"

// init declares the thresholds of the rule with their defaults and domains, and registers the rule. It runs before any detector is used,
// as detector.Register requires.
func init() {
	detector.DeclareThreshold(thStuckMinutes, 1, "minutes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thStuckFraction, 0.5, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareThreshold(thStuckGroupCount, 100, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.Register(stuck)
}

// stuckRule is the conc.deadlock detector. It is stateless: the thresholds come with each call.
type stuckRule struct{}

// stuck is the registered instance of the rule.
var stuck stuckRule

// Code returns the problem code of the rule, conc.deadlock (PRJ-04 §3 P-CON-02).
func (stuckRule) Code() string { return "conc.deadlock" }

// Needs lists the goroutine profile, whose dump the rule reads. A profile without the dump is not evaluable (see Detect).
func (stuckRule) Needs() []report.Kind { return []report.Kind{report.KindGoroutine} }

// Detect applies R3 to the dump of b. The rule fires when the share of stuck goroutines is above stuck_fraction, or when one group of them
// is above stuck_group_count. The finding is critical above a share of 90%, and its location is the group that waits longest.
// Example: with the defaults, 60 of 100 application goroutines in sync.Mutex.Lock for 2 minutes give a share of 0,60 above 0,50, so
// the finding is high; 95 of 100 give critical. A dump with no minutes in the header (WaitMinutes 0) is not counted at the default
// stuck_min_minutes of 1, because the runtime writes the minutes only after a GC has scanned the goroutine (RFC-0006 §10.1, BE-F1-010).
func (stuckRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, ok := b.Dump()
	if !ok {
		return nil, detector.NotEvaluable("goroutine dump not collected")
	}
	groups, f := stuckGroups(d, int(t.Get(thStuckMinutes)))
	biggest := 0
	for _, g := range groups {
		biggest = max(biggest, g.Count)
	}
	if f <= t.Get(thStuckFraction) && float64(biggest) <= t.Get(thStuckGroupCount) {
		return nil, nil
	}
	// The longest wait comes first; the stable sort keeps the largest count first between equal waits, as Groups gives them.
	order := slices.Clone(groups)
	slices.SortStableFunc(order, func(a, b analysis.GoroutineGroup) int { return cmp.Compare(b.MaxWaitMinutes, a.MaxWaitMinutes) })
	loc, att := siteOf(order[0].Stack)
	sev := report.SeverityHigh
	if f > criticalFraction {
		sev = report.SeverityCritical
	}
	ev := []report.Evidence{{Metric: "stuck_fraction", Value: f, Unit: "ratio", Threshold: t.Get(thStuckFraction)}}
	for i, g := range order[:min(maxListed, len(order))] {
		l, _ := siteOf(g.Stack)
		note := fmt.Sprintf("%s at %s:%d", g.State, l.Function, l.Line)
		if g.MaxWaitMinutes > 0 {
			note += fmt.Sprintf(", waiting %d min", g.MaxWaitMinutes)
			if i == 0 {
				note = "waiting longest: " + note
			}
		}
		ev = append(ev, report.Evidence{Metric: "stuck_goroutines", Value: float64(g.Count), Unit: "count", Threshold: t.Get(thStuckGroupCount), Note: note})
	}
	return []report.Finding{{
		Code:        "conc.deadlock",
		Severity:    sev,
		Confidence:  report.ConfidenceMedium,
		Location:    loc,
		Attribution: att,
		Profile:     string(report.KindGoroutine),
		Evidence:    ev,
	}}, nil
}

// stuckGroups returns the goroutines of d that wait on a synchronization for at least minMinutes, grouped as Groups gives them, and the
// share they make of the application goroutines (RFC-0006 §5 R3). The runtime's goroutines and the library's are not in the count. A wait
// with no known minutes (0) counts only when minMinutes is 0, because then the minutes do not protect against an idle server.
// It returns no group and a share of 0 when d has no application goroutine.
func stuckGroups(d *analysis.GoroutineDump, minMinutes int) ([]analysis.GoroutineGroup, float64) {
	app := 0
	var stuck []analysis.GoroutineInfo
	for _, g := range d.Goroutines {
		if !isApplication(g) {
			continue
		}
		app++
		// The state goes without its GC flags, so that flagged and unflagged goroutines of one stack are one group and the note is the wait.
		if g.State = waitState(g.State); analysis.IsSyncWait(g.State) && g.WaitMinutes >= minMinutes {
			stuck = append(stuck, g)
		}
	}
	if app == 0 {
		return nil, 0
	}
	sub := analysis.GoroutineDump{Goroutines: stuck}
	return sub.Groups(), float64(len(stuck)) / float64(app)
}

// isApplication reports whether g is application code: it has a frame that is neither the runtime's nor the library's. A goroutine with
// only runtime frames is a runtime goroutine (RFC-0006 §5 R3).
func isApplication(g analysis.GoroutineInfo) bool {
	for _, f := range g.Stack {
		if f.Origin != report.OriginRuntime && !isLibrary(f.Function) {
			return true
		}
	}
	return false
}

// gcFlags are the flags the runtime adds to a state once a GC has scanned the goroutine. They tell about the collection, not about the wait.
var gcFlags = []string{" (leaked)", " (scan)"}

// waitState returns state without its GC flags, so that IsSyncWait reads the wait: "sync.Mutex.Lock (leaked)" is "sync.Mutex.Lock". Only
// the flags are removed; "chan receive (nil chan)" keeps its reason, which R3 does not count (RFC-0006 §10.1).
func waitState(state string) string {
	for trimmed := true; trimmed; {
		trimmed = false
		for _, f := range gcFlags {
			if s := strings.TrimSuffix(state, f); s != state {
				state, trimmed = s, true
			}
		}
	}
	return state
}

// isLibrary reports whether fn is a function of the gopherscope library, and not of its sample programs.
func isLibrary(fn string) bool {
	return strings.HasPrefix(fn, libraryModule) && !strings.HasPrefix(fn, sampleProgs)
}

// siteOf returns the place a stack is charged to, as StackSample.Site does (ADR-0005): its first user frame as user, else its first
// frame that is not the runtime's as nearest, else its leaf as nearest. It reads the origins that the analysis already set on the frames.
func siteOf(stack []analysis.Frame) (report.Location, report.Attribution) {
	for _, f := range stack {
		if f.Origin == report.OriginUser {
			return locOf(f), report.AttributionUser
		}
	}
	for _, f := range stack {
		if f.Origin != report.OriginRuntime {
			return locOf(f), report.AttributionNearest
		}
	}
	if len(stack) == 0 {
		return report.Location{}, report.AttributionNearest
	}
	return locOf(stack[0]), report.AttributionNearest
}

// locOf turns a frame into the Location of the report. The package is the path before the first dot after the last slash, as the analysis
// reads it (analysis/origin.go).
func locOf(f analysis.Frame) report.Location {
	slash := strings.LastIndexByte(f.Function, '/')
	pkg := f.Function
	if dot := strings.IndexByte(f.Function[slash+1:], '.'); dot >= 0 {
		pkg = f.Function[:slash+1+dot]
	}
	return report.Location{Function: f.Function, Package: pkg, File: f.File, Line: int(f.Line)}
}
