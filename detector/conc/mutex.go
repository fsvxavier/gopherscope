// File mutex.go holds the rule conc.mutex_contention (RFC-0006 §5 R4): the time the goroutines wait for a lock in the window, charged to
// the line of the Unlock where the critical section ends. It also holds the lock catalogs that the channel rule and the waiters read
// (RFC-0006 §5 R5), and the window that both rules divide by (RFC-0006 §6, §10.1).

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

// The notes of the evidence. unlockNote is R4's point (ADR-0005 §8); accumulatedNote says the window is the uptime (RFC-0006 §6).
const (
	unlockNote       = "line of Unlock; the critical section ends here"
	accumulatedNote  = "accumulated since process start"
	runtimeLockNote  = "contention in a runtime lock, not in user code"
	runtimeLockField = "runtime_lock_delay"
)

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

// Needs lists the mutex profile, which the rule reads. The block profile is read only for the waiters, when it is there.
func (mutexContention) Needs() []report.Kind { return []report.Kind{report.KindMutex} }

// Detect applies R4 to the mutex profile of b over its window (see window). A site fires when its delay over the window is above
// conc.mutex_wait_ratio. A contended runtime lock on the same line joins that finding as its own evidence (runtime_lock_delay); on a
// line without a user finding it is an info finding of its own. Over an accumulated window the finding is at most low.
// Example: 8 s of delay on the Unlock of Cache.Put in a window of 10 s is a ratio of 0.8, above 0.5, so the finding fires with confidence high.
func (mutexContention) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, span, acc, err := window(b, report.KindMutex, "mutex delta not available")
	if err != nil {
		return nil, err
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
	rt, err := d.ByUserFrame(valueDelay, d.Match(leafNamed(catRuntimeLock, goVersion)))
	if err != nil {
		return nil, err
	}
	rtAt := siteIndex(rt)
	joined := map[report.Location]bool{}

	sev, conf := report.SeverityMedium, report.ConfidenceHigh
	if acc {
		sev, conf = report.SeverityLow, report.ConfidenceLow
	}
	var out []report.Finding
	for _, s := range sites {
		ratio := float64(s.Value) / float64(span)
		if ratio <= thr {
			continue
		}
		c := n[keyOf(s)].Value
		ratioEv := report.Evidence{Metric: "wait_ratio", Value: ratio, Unit: "ratio", Threshold: thr, WindowNS: int64(span)}
		if acc {
			ratioEv.Note = accumulatedNote
		}
		ev := []report.Evidence{
			{Metric: valueDelay, Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span), Note: unlockNote},
			ratioEv,
			{Metric: valueContentions, Value: float64(c), Unit: "count"},
		}
		if c > 0 {
			ev = append(ev, report.Evidence{Metric: "avg_wait", Value: float64(s.Value) / float64(c), Unit: "nanoseconds"})
		}
		if r, ok := rtAt[keyOf(s)]; ok {
			ev = append(ev, report.Evidence{Metric: runtimeLockField, Value: float64(r.Value), Unit: "nanoseconds", WindowNS: int64(span), Note: runtimeLockNote})
			joined[s.Location] = true
		}
		out = append(out, report.Finding{
			Code:        "conc.mutex_contention",
			Severity:    sev,
			Confidence:  conf,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindMutex),
			Evidence:    ev,
			Runbook:     "conc-mutex-contention",
		})
	}
	out = attachWaiters(out, waitersOf(b, goVersion))
	for _, r := range rt {
		if joined[r.Location] {
			continue
		}
		out = append(out, report.Finding{
			Code:        "conc.mutex_contention",
			Subtype:     "runtime_lock",
			Severity:    report.SeverityInfo,
			Confidence:  report.ConfidenceHigh,
			Location:    r.Location,
			Attribution: r.Attribution,
			Profile:     string(report.KindMutex),
			Evidence:    []report.Evidence{{Metric: valueDelay, Value: float64(r.Value), Unit: "nanoseconds", WindowNS: int64(span), Note: runtimeLockNote}},
			Runbook:     "conc-mutex-contention",
		})
	}
	return out, nil
}

// window returns the profile of kind that a rule divides by, the time of that window and whether the time is accumulated since the process
// started (RFC-0006 §6, §10.1). With the delta of two portraits the window is the time between them. With one portrait and a known uptime
// the window is the uptime and the accumulated flag is set, so the rule lowers its confidence. Without either it returns reason as a
// not-evaluable error: a silent zero would read as no contention.
func window(b *analysis.Bundle, kind report.Kind, reason string) (*analysis.ProfileView, time.Duration, bool, error) {
	if d, ok := b.Delta(kind); ok {
		if span, ok := b.DeltaSpan(kind); ok && span > 0 {
			return d, span, false, nil
		}
	}
	if v, ok := b.View(kind); ok && b.Meta().Uptime > 0 {
		return v, b.Meta().Uptime, true, nil
	}
	return nil, 0, false, detector.NotEvaluable(reason)
}

// waitersOf returns, by function, the evidence "waiter" of the goroutines that wait for a lock in the block delta of b (R5). The key is
// the function that calls the Lock, the same function as the Unlock of a finding (see attachWaiters). It is empty without a block delta:
// the waiters help the reader and are not a condition of R4.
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
		out[s.Location.Function] = append(out[s.Location.Function], report.Evidence{
			Metric: "waiter", Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span),
			Note: fmt.Sprintf("waits for a lock called at %s:%d", s.Location.File, s.Location.Line),
		})
	}
	return out
}

// attachWaiters gives the waits of waiters to one finding per function: the one of that function with the largest delay, so a wait is
// counted once. shortcut: the profiles do not name the lock, so a Lock and an Unlock in the same function are taken as the same mutex;
// upgrade when the lock has an identity in the profile (review B2 of PR #25).
func attachWaiters(fs []report.Finding, waiters map[string][]report.Evidence) []report.Finding {
	best := map[string]int{}
	for i, f := range fs {
		j, ok := best[f.Location.Function]
		if !ok || f.Evidence[0].Value > fs[j].Evidence[0].Value {
			best[f.Location.Function] = i
		}
	}
	for fn, i := range best {
		fs[i].Evidence = append(fs[i].Evidence, waiters[fn]...)
	}
	return fs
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
