// File event.go declares the events of a session that WithObserver receives (RFC-0014 §4.1, §5 R1, R2): their kinds, Event, StepInfo,
// and publish, which calls each observer in the order it was registered, isolated from the session and from the other observers.

package gopherscope

import (
	"context"
	"errors"
	"fmt"
	"runtime/pprof"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// EventKind is the kind of an Event: "session.start", "step.end", "session.end" or "denied" (RFC-0014 §4.1).
type EventKind string

// The kinds of Event. A session publishes one EventSessionStart, zero or more EventStepEnd and exactly one EventSessionEnd, including when
// it fails, is cancelled or panics; a request the API refuses publishes EventDenied (RFC-0014 §5 R1).
const (
	// EventSessionStart is the value "session.start" of EventKind.
	EventSessionStart EventKind = "session.start"
	// EventStepEnd is the value "step.end" of EventKind.
	EventStepEnd EventKind = "step.end"
	// EventSessionEnd is the value "session.end" of EventKind.
	EventSessionEnd EventKind = "session.end"
	// EventDenied is the value "denied" of EventKind.
	EventDenied EventKind = "denied"
)

// Event is one notification to the observers of WithObserver (RFC-0014 §4.1). Parent is the context of whoever asked for the session:
// it may already be cancelled when the observer reads it, so an observer reads values from it and does not wait on it. Report is the
// report that Run returns, the same pointer: an observer must not change it.
type Event struct {
	Kind      EventKind
	Time      time.Time
	SessionID string
	Recipe    string
	Trigger   string          // "manual", "auto" or "cli" (DER-02 §2)
	Parent    context.Context // context of whoever asked for the session; may be nil
	Step      *StepInfo       // only in EventStepEnd
	Report    *report.Report  // only in EventSessionEnd; the report that Run returns; must not be changed
	Reason    string          // only in EventDenied: "unauthorized", "rate_limited" or "busy"
}

// StepInfo describes a finished step of a session (RFC-0014 §4.1). Name is "collect:<kind>" for a profile or "analyze"; Skipped gives
// the reason when the step did not collect its profile.
type StepInfo struct {
	Name    string
	Start   time.Time
	End     time.Time
	Skipped string
}

// publish calls every observer of the Scope with ev, in the order of registration (RFC-0014 §5 R2). With no observer it does nothing and
// allocates nothing. ctx carries the labels of the caller: the observer runs with them plus gopherscope=1, so its CPU is left out of the
// analysis, and the labels of the caller are restored when it returns.
func (s *Scope) publish(ctx context.Context, ev Event) {
	for _, fn := range s.cfg.observers {
		s.notify(ctx, fn, ev)
	}
}

// notify calls one observer. A panic in it is recovered and logged as gopherscope.observer.panic, so neither the session nor the other
// observers stop (RFC-0014 §5 R2). The observer is called in the goroutine of the session: it must return quickly, because nothing
// bounds how long it runs, and no goroutine is started for it (ADR-0006).
func (s *Scope) notify(ctx context.Context, fn func(Event), ev Event) {
	if ctx == nil {
		ctx = context.Background()
	}
	pprof.Do(ctx, pprof.Labels(analysis.SelfLabel, "1"), func(context.Context) {
		defer func() {
			if v := recover(); v != nil {
				s.cfg.logger.Error("gopherscope.observer.panic", "kind", string(ev.Kind), "session_id", ev.SessionID, "err", fmt.Sprint(v))
			}
		}()
		fn(ev)
	})
}

// endEvent publishes EventSessionEnd for a session that started. It is deferred by session, after recoverPanic, so a panic is already an
// error here. A cancelled session has an error that wraps context.Canceled; any other error is a failure. A session that never started
// (a recipe refused, or ErrBusy) publishes nothing. Without a report, as when collection fails, the event carries a report that has only
// the session.
func (s *Scope) endEvent(m sessionMeta, recipe string, started time.Time, began bool, rep *report.Report, err error) {
	if !began {
		return
	}
	state := report.StateDone
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		state = report.StateCanceled
	default:
		state = report.StateFailed
	}
	if rep == nil {
		rep = &report.Report{SchemaVersion: report.SchemaVersion, Session: report.Session{ID: m.id, Actor: m.actor, State: state,
			Recipe: recipe, Trigger: m.trigger, StartedAt: started.UTC(), FinishedAt: time.Now().UTC()}}
	}
	s.publish(m.parent, Event{Kind: EventSessionEnd, Time: time.Now(), SessionID: m.id, Recipe: recipe, Trigger: string(m.trigger),
		Parent: m.parent, Report: rep})
}
