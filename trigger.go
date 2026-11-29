// File trigger.go holds the automatic trigger of WithTrigger (RFC-0012 §5 R8): the types Trigger and MetricsSnapshot, the ready conditions
// HeapAbove, GoroutinesAbove, GrowingFor and AnyOf, and the goroutine that reads the metrics every Every, asks the Condition and runs the
// recipe as a session of its own when the Condition fires and neither the Cooldown nor the MinInterval blocks it. The goroutine exists
// only when WithTrigger is given, and Close ends it (RFC-0012 §5 R8, ADR-0006).

package gopherscope

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

const (
	// defaultEvery is the observation interval of a Trigger whose Every is zero (RFC-0012 §5 R8).
	defaultEvery = 30 * time.Second
	// minEvery is the shortest observation interval: a shorter one is a permanent cost in the process of the service.
	minEvery = 5 * time.Second
	// historySize is how many earlier observations a MetricsSnapshot carries in History.
	historySize = 10
)

// Seams of the trigger: the clock, the metrics reader, the ticker, the recipe lookup and the busy check. The tests replace them; the code does not.
var (
	now          = time.Now
	read         = readMetrics
	lookupRecipe = collector.Named
	isBusy       = func(s *Scope) bool { return s.coll.Busy() }
	newTicker    = func(every time.Duration) (<-chan time.Time, func()) {
		t := time.NewTicker(every)
		return t.C, t.Stop
	}
)

// Trigger is the configuration of WithTrigger (RFC-0012 §4.1). Every is how often the metrics are read: zero means 30 s, and it must be at
// least 5 s. Condition sees each observation and returns the name of the recipe to run and whether to run it. Cooldown is the time after a
// session starts in which the trigger does not fire again; zero means Every.
type Trigger struct {
	Every     time.Duration
	Condition func(m MetricsSnapshot) (recipe string, fire bool)
	Cooldown  time.Duration
}

// MetricsSnapshot is one observation of runtime/metrics, passed to a Condition (RFC-0012 §4.1). HeapInuseBytes, Goroutines and
// GCCPUFraction are read as RFC-0012 §10.1 says; GCCPUFraction is the share of CPU spent in the GC since the start of the process. History
// holds up to the ten observations before this one, oldest first, and they carry no History of their own.
type MetricsSnapshot struct {
	Time           time.Time
	HeapInuseBytes uint64
	Goroutines     int
	GCCPUFraction  float64
	History        []MetricsSnapshot
}

// HeapAbove returns a Condition that fires recipe when the heap in use is above bytes. The comparison is strict: a heap of exactly bytes
// does not fire. For example HeapAbove(512<<20, "memory-growth") fires at 512 MiB plus one byte (RFC-0012 §5 R8).
func HeapAbove(bytes uint64, recipe string) func(MetricsSnapshot) (string, bool) {
	return func(m MetricsSnapshot) (string, bool) { return recipe, m.HeapInuseBytes > bytes }
}

// GoroutinesAbove returns a Condition that fires recipe when the number of goroutines is above n. The comparison is strict, as in HeapAbove.
// For example GoroutinesAbove(10000, "goroutine-growth") fires at 10001 goroutines (RFC-0012 §5 R8).
func GoroutinesAbove(n int, recipe string) func(MetricsSnapshot) (string, bool) {
	return func(m MetricsSnapshot) (string, bool) { return recipe, m.Goroutines > n }
}

// GrowingFor returns a Condition that fires recipe when the heap in use grew at each of the last n observations, the current one included:
// n observations make n-1 steps, all strictly increasing (RFC-0012 §5 R8). It reads n-1 earlier observations from History, which keeps ten,
// so it never fires for n above 11, nor for n below 2. For example GrowingFor(5, "memory-growth") at a 30 s Every needs two minutes of growth.
func GrowingFor(n int, recipe string) func(MetricsSnapshot) (string, bool) {
	return func(m MetricsSnapshot) (string, bool) {
		if n < 2 || len(m.History) < n-1 {
			return recipe, false
		}
		last := m.HeapInuseBytes
		for _, h := range slices.Backward(m.History[len(m.History)-(n-1):]) {
			if h.HeapInuseBytes >= last {
				return recipe, false
			}
			last = h.HeapInuseBytes
		}
		return recipe, true
	}
}

// AnyOf returns a Condition that tries conds in order and fires the recipe of the first one that fires (RFC-0012 §5 R8). With no condition
// that fires, it does not fire.
func AnyOf(conds ...func(MetricsSnapshot) (string, bool)) func(MetricsSnapshot) (string, bool) {
	return func(m MetricsSnapshot) (string, bool) {
		for _, c := range conds {
			if recipe, ok := c(m); ok {
				return recipe, true
			}
		}
		return "", false
	}
}

// startTrigger starts the trigger goroutine of t and returns at once. It warns, once for each name, about a metric that this Go version
// lacks: the field then stays at zero (RFC-0012 §10.1).
func (s *Scope) startTrigger(t Trigger) {
	for _, name := range missingMetrics(metricNames) {
		s.cfg.logger.Warn("gopherscope.trigger.metric_missing", "metric", name)
	}
	tick, stop := newTicker(t.Every)
	go s.watch(t, tick, stop)
}

// watch is the body of the trigger goroutine. It runs until Close, and it calls stop when it returns. Each tick reads the metrics and asks
// the Condition; when it fires, and neither the Cooldown nor the MinInterval blocks it, the recipe runs here as a session. A fire that finds
// another session running is denied and not queued: the next observation tries again (RFC-0012 §5 R2, R4, R8).
func (s *Scope) watch(t Trigger, tick <-chan time.Time, stop func()) {
	defer stop()
	var (
		hist    []MetricsSnapshot // the last observations, oldest first, each without its own History
		fired   time.Time         // when the last session this trigger started began; zero until one does
		noRecip = map[string]bool{}
	)
	for {
		select {
		case <-s.closed:
			return
		case <-tick:
		}
		// A tick that races with Close must not start a session after it.
		select {
		case <-s.closed:
			return
		default:
		}
		cur := read()
		cur.Time = now()
		cur.History = slices.Clone(hist)
		recipe, fire := s.check(t.Condition, cur)
		cur.History = nil
		hist = append(hist, cur)
		if len(hist) > historySize {
			hist = hist[len(hist)-historySize:]
		}
		if !fire {
			continue
		}
		if !fired.IsZero() && cur.Time.Before(fired.Add(t.Cooldown)) {
			continue
		}
		if ended := s.lastSessionEnd(); !ended.IsZero() && s.cfg.limits.MinInterval > 0 && cur.Time.Sub(ended) < s.cfg.limits.MinInterval {
			s.denyAuto("rate_limited")
			continue
		}
		rc, ok := lookupRecipe(recipe)
		if !ok {
			if !noRecip[recipe] {
				noRecip[recipe] = true
				s.cfg.logger.Error("gopherscope.trigger.recipe", "recipe", recipe)
			}
			continue
		}
		if err := s.runAuto(rc); errors.Is(err, collector.ErrBusy) {
			s.denyAuto("busy")
			continue
		}
		fired = cur.Time
	}
}

// check calls the Condition. A panic in it is logged and counts as no fire, so the next observation runs (RFC-0012 §5 R8).
func (s *Scope) check(cond func(MetricsSnapshot) (string, bool), m MetricsSnapshot) (recipe string, fire bool) {
	defer func() {
		if v := recover(); v != nil {
			s.cfg.logger.Error("gopherscope.trigger.panic", "err", fmt.Sprint(v))
			recipe, fire = "", false
		}
	}()
	return cond(m)
}

// runAuto runs rc as a session of the trigger and stores its outcome, as the runner of the HTTP API stores a manual one (RFC-0009 §5 R2).
// When another session runs, it returns collector.ErrBusy at once: then nothing is logged or stored.
func (s *Scope) runAuto(rc collector.Recipe) error {
	if isBusy(s) {
		return collector.ErrBusy
	}
	id := newSessionID()
	started := time.Now()
	s.cfg.logger.Info("gopherscope.session.start", "session_id", id, "recipe", rc.Name, "actor", "", "trigger", string(report.TriggerAuto))
	rep, _, err := s.session(context.Background(), rc, sessionMeta{id: id, trigger: report.TriggerAuto, parent: context.Background(), limited: true})
	if errors.Is(err, collector.ErrBusy) {
		return err
	}
	finished := time.Now()
	e := &httpapi.Entry{ID: id, State: report.StateDone, Recipe: rc.Name, StartedAt: started, FinishedAt: finished, Report: rep}
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		e.State = report.StateCanceled
	default:
		e.State, e.Err = report.StateFailed, err.Error()
	}
	var findings int
	var severity report.Severity
	if rep != nil {
		findings, severity = len(rep.Findings), rep.Summary.MaxSeverity
	}
	s.cfg.logger.Info("gopherscope.session.end", "session_id", id, "state", string(e.State), "duration", finished.Sub(started),
		"findings", findings, "max_severity", string(severity))
	s.cfg.store.Put(e)
	return nil
}

// denyAuto logs a fire of the trigger that did not start a session: another session runs, or the MinInterval has not passed (RFC-0012 §8).
func (s *Scope) denyAuto(reason string) {
	s.cfg.logger.Warn("gopherscope.denied", "reason", reason, "trigger", string(report.TriggerAuto))
}
