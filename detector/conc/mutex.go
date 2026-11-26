// File mutex.go holds the rule conc.mutex_contention (RFC-0006 §5 R4): the time the goroutines wait for a lock in the window, charged to
// the line of the Unlock where the critical section ends. It also holds the lock catalogs that the channel rule and the waiters read
// (RFC-0006 §5 R5), and the site key that both rules use.

package conc

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// thMutexRatio is the threshold of R4: seconds of waiting per second of the window, above which the rule fires (ADR-0013, default 0,5).
const thMutexRatio = "conc.mutex_wait_ratio"

// The catalogs of the lock rules. catUnlocks are the leaves of the mutex profile, which is taken at Unlock; catLocks are the leaves of
// the goroutines that wait for a lock in the block profile (R5); catRuntimeLock is the contended lock inside the runtime (R4).
const (
	catUnlocks     = "conc.unlocks"
	catLocks       = "conc.locks"
	catRuntimeLock = "conc.runtime_lock"
)

// The values the rules read from the mutex and block profiles. They are the names of Go's sample types, read by name, never by index.
const (
	valueDelay       = "delay"
	valueContentions = "contentions"
)

// The text of the note on the evidence of R4 (ADR-0005 §8): the finding points at the Unlock, not at the goroutine that waited.
const unlockNote = "line of Unlock; the critical section ends here"

// mutexContention is the rule conc.mutex_contention (RFC-0006 §5 R4). It implements detector.Detector.
type mutexContention struct{}

// init declares the threshold of R4 and the catalogs of the locks, and registers the rule. The catalogs name the exact functions, because
// a SymbolEntry matches a package or an exact name, and a method has no prefix form.
func init() {
	detector.DeclareThreshold(thMutexRatio, 0.5, "ratio", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareSymbols(catUnlocks,
		detector.SymbolEntry{Exact: "sync.(*Mutex).Unlock"},
		detector.SymbolEntry{Exact: "sync.(*RWMutex).Unlock"},
		detector.SymbolEntry{Exact: "sync.(*RWMutex).RUnlock"},
	)
	// shortcut: internal/sync.(*Mutex).lockSlow is the leaf of a Lock wait since Go 1.24; sync.(*Mutex).Lock is listed for the older leaf.
	detector.DeclareSymbols(catLocks,
		detector.SymbolEntry{Exact: "sync.(*Mutex).Lock"},
		detector.SymbolEntry{Exact: "internal/sync.(*Mutex).lockSlow"},
		detector.SymbolEntry{Exact: "sync.(*RWMutex).Lock"},
		detector.SymbolEntry{Exact: "sync.(*RWMutex).RLock"},
	)
	detector.DeclareSymbols(catRuntimeLock, detector.SymbolEntry{Exact: "runtime._LostContendedRuntimeLock"})
	detector.Register(mutexContention{})
}

// Code returns "conc.mutex_contention", the problem code of PRJ-04 §3 P-CON-03.
func (mutexContention) Code() string { return "conc.mutex_contention" }

// Needs lists the mutex profile, which the rule reads as a delta. The block profile is read only for the waiters, when it is there.
func (mutexContention) Needs() []report.Kind { return []report.Kind{report.KindMutex} }

// Detect applies R4 to the mutex delta of b. The window W is the time between the two portraits (DeltaSpan), not the window of a CPU
// profile. A site fires when its delay over W is above conc.mutex_wait_ratio; a sample of the runtime lock gives its own info finding.
// Without a delta the rule is not evaluated: a single portrait is a total since the start, so it has no window to divide by (RFC-0006 §10.1).
// Example: 8 s of delay on the Unlock of Cache.Put in a window of 10 s is a ratio of 0.8, above 0.5, so the finding fires with confidence high.
func (mutexContention) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, ok := b.Delta(report.KindMutex)
	span, spanOK := b.DeltaSpan(report.KindMutex)
	if !ok || !spanOK || span <= 0 {
		return nil, detector.NotEvaluable("mutex delta not available")
	}
	goVersion := b.Meta().GoVersion
	thr := t.Get(thMutexRatio)
	unlocks := d.Match(leafNamed(catUnlocks, goVersion))
	sites, err := d.ByUserFrame(valueDelay, unlocks)
	if err != nil {
		return nil, err
	}
	counts, err := d.ByUserFrame(valueContentions, unlocks)
	if err != nil {
		return nil, err
	}
	n := siteIndex(counts)
	waiters := waitersOf(b, goVersion)

	var out []report.Finding
	for _, s := range sites {
		ratio := float64(s.Value) / float64(span)
		if ratio <= thr {
			continue
		}
		c := n[keyOf(s)].Value
		ev := []report.Evidence{
			{Metric: valueDelay, Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span), Note: unlockNote},
			{Metric: "wait_ratio", Value: ratio, Unit: "ratio", Threshold: thr, WindowNS: int64(span)},
			{Metric: valueContentions, Value: float64(c), Unit: "count"},
		}
		if c > 0 {
			ev = append(ev, report.Evidence{Metric: "avg_wait", Value: float64(s.Value) / float64(c), Unit: "nanoseconds"})
		}
		ev = append(ev, waiters[s.Location.Package]...)
		out = append(out, report.Finding{
			Code:        "conc.mutex_contention",
			Severity:    report.SeverityMedium,
			Confidence:  report.ConfidenceHigh,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindMutex),
			Evidence:    ev,
			Runbook:     "conc-mutex-contention",
		})
	}
	return append(out, runtimeLockFindings(d, goVersion, span)...), nil
}

// runtimeLockFindings returns one info finding per site of a contended lock inside the runtime (R4). It is not a user lock, so it does
// not take the threshold: any delay there is named, with the user frame that led to it when the stack has one.
func runtimeLockFindings(d *analysis.ProfileView, goVersion string, span time.Duration) []report.Finding {
	sites, err := d.ByUserFrame(valueDelay, d.Match(leafNamed(catRuntimeLock, goVersion)))
	if err != nil {
		return nil
	}
	var out []report.Finding
	for _, s := range sites {
		out = append(out, report.Finding{
			Code:        "conc.mutex_contention",
			Subtype:     "runtime_lock",
			Severity:    report.SeverityInfo,
			Confidence:  report.ConfidenceHigh,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindMutex),
			Evidence:    []report.Evidence{{Metric: valueDelay, Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span), Note: "contention in a runtime lock, not in user code"}},
			Runbook:     "conc-mutex-contention",
		})
	}
	return out
}

// waitersOf returns, by package, the evidence "waiter" of the goroutines that wait for a lock in the block delta of b (R5). Each package
// gets the waits whose lock is called from it, so the mutex finding of that package can say who was waiting. It is empty without a
// block delta: the waiters are a help to the reader, not a condition of R4.
func waitersOf(b *analysis.Bundle, goVersion string) map[string][]report.Evidence {
	out := map[string][]report.Evidence{}
	bd, ok := b.Delta(report.KindBlock)
	span, spanOK := b.DeltaSpan(report.KindBlock)
	if !ok || !spanOK {
		return out
	}
	sites, err := bd.ByUserFrame(valueDelay, bd.Match(leafNamed(catLocks, goVersion)))
	if err != nil {
		return out
	}
	for _, s := range sites {
		out[s.Location.Package] = append(out[s.Location.Package], report.Evidence{
			Metric: "waiter", Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span),
			Note: fmt.Sprintf("waits for a lock called at %s:%d", s.Location.File, s.Location.Line),
		})
	}
	return out
}

// leafNamed returns a matcher for the samples whose leaf, the first frame, is named by the catalog name for goVersion. A catalog that
// matches any frame would also take a wait with a lock deeper in the stack, which is not the wait of the goroutine itself.
func leafNamed(name, goVersion string) analysis.Matcher {
	m := detector.Symbols(name).Matcher(goVersion)
	return func(s analysis.StackSample) bool {
		return len(s.Stack) > 0 && m(analysis.StackSample{Stack: s.Stack[:1]})
	}
}

// keyOf returns the siteKey (leak.go) of a site, the key of the join between two ByUserFrame results.
func keyOf(s analysis.SiteStat) siteKey { return siteKey{s.Location, s.Attribution} }

// siteIndex maps each site to its row, so that the contentions of a site are read by its key.
func siteIndex(rows []analysis.SiteStat) map[siteKey]analysis.SiteStat {
	out := make(map[siteKey]analysis.SiteStat, len(rows))
	for _, r := range rows {
		out[keyOf(r)] = r
	}
	return out
}
