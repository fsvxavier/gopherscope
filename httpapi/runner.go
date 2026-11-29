// File runner.go runs a collection session in a goroutine of its own, not tied to the request that started it, and writes the
// result to the store (RFC-0009 §5 R2, ADR-0006). The runner owns that goroutine: Wait waits for it and Cancel stops it. It also
// checks the interval between sessions (RFC-0012 §5 R2) and writes the records of their start and end (§8).

package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// sessionMargin is added to the window and the pair gap for the snapshots and the cleanup (RFC-0009 §5 R2).
const sessionMargin = 30 * time.Second

// runner starts sessions in the background. It keeps one goroutine per running session and no other.
type runner struct {
	svc    Service
	store  Store
	busy   func() bool // optional: reports a session running in the process; Start refuses at once when it does
	log    *slog.Logger
	now    func() time.Time
	lim    limiter          // guarded by mu, like cancels
	extEnd func() time.Time // optional: the end of the last session run outside the API (Config.LastEnd)

	wg      sync.WaitGroup
	mu      sync.Mutex
	cancels map[string]context.CancelFunc // running sessions only
}

// newRunner returns a runner that runs sessions with svc, keeps them in store and asks busy before it starts one. Its log discards
// the records and its clock is time.Now until the New of the API sets them.
func newRunner(svc Service, store Store, busy func() bool) *runner {
	return &runner{svc: svc, store: store, busy: busy, log: slog.New(slog.DiscardHandler), now: time.Now, cancels: map[string]context.CancelFunc{}}
}

// Start begins a session and returns its identifier at once, while the session runs in its own goroutine. When busy reports a
// session running, it returns collector.ErrBusy and creates no entry; when the interval since the last session has not passed, it
// returns a *rateLimitedError and creates no entry. The context of the session expires after recipe.Window + recipe.PairGap +
// sessionMargin, a bound that is never shorter than the session needs.
func (r *runner) Start(recipe collector.Recipe, meta Meta) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	// The checks and the registration share one critical section, so two concurrent starts cannot both pass them (RFC-0009 §5 R2, R4).
	r.mu.Lock()
	if len(r.cancels) > 0 || (r.busy != nil && r.busy()) {
		r.mu.Unlock()
		return "", collector.ErrBusy
	}
	if r.extEnd != nil {
		if e := r.extEnd(); e.After(r.lim.lastEnd) {
			r.lim.ended(e)
		}
	}
	if wait := r.lim.retryAfter(r.now()); wait > 0 {
		r.mu.Unlock()
		return "", &rateLimitedError{retryAfter: wait}
	}
	meta.ID = id
	ctx, cancel := context.WithTimeout(context.Background(), recipe.Window+recipe.PairGap+sessionMargin)
	start := &Entry{ID: id, State: report.StateCollecting, Recipe: recipe.Name, Actor: meta.Actor, StartedAt: r.now()}
	r.cancels[id] = cancel
	r.mu.Unlock()
	r.log.Info("gopherscope.session.start", "session_id", id, "recipe", recipe.Name, "actor", meta.Actor, "trigger", meta.Trigger)
	r.store.Put(start)
	r.wg.Add(1)
	go r.run(ctx, cancel, start, recipe, meta)
	return id, nil
}

// Cancel stops the running session id: its context is cancelled and the session ends in canceled. It reports false when no
// session with that id is running, which includes a session that already finished.
func (r *runner) Cancel(id string) bool {
	r.mu.Lock()
	cancel, ok := r.cancels[id]
	r.mu.Unlock()
	if ok {
		cancel()
	}
	return ok
}

// Wait blocks until every session started so far has finished. The tests use it, and so does the closing of the service.
func (r *runner) Wait() {
	r.wg.Wait()
}

// run is the body of a session goroutine. It calls the Service, turns the outcome into a final state and stores the final entry
// as a new Entry, so a reader of the collecting entry never sees it change. The session leaves the running set, and its end is
// stamped for the interval, before the final entry is stored: a client that reads the final state can start the next session at once.
func (r *runner) run(ctx context.Context, cancel context.CancelFunc, start *Entry, recipe collector.Recipe, meta Meta) {
	defer r.wg.Done()
	res := r.call(ctx, recipe, meta)
	done := *start
	done.FinishedAt = r.now()
	done.Report = res.Report
	done.Raw = res.Raw
	if res.Err != nil {
		done.Err = res.Err.Error()
	}
	switch {
	case ctx.Err() == context.Canceled:
		done.State = report.StateCanceled
		done.Err = "" // DER-02 §2: error is set only when failed
	case res.Err != nil:
		done.State = report.StateFailed
	default:
		done.State = report.StateDone
	}
	r.mu.Lock()
	delete(r.cancels, start.ID)
	r.lim.ended(done.FinishedAt)
	r.mu.Unlock()
	r.logEnd(&done)
	r.store.Put(&done)
	cancel()
}

// logEnd writes gopherscope.session.end (RFC-0012 §8) with the state, the duration and the findings of the session.
func (r *runner) logEnd(done *Entry) {
	var findings int
	var maxSeverity report.Severity
	if done.Report != nil {
		findings = len(done.Report.Findings)
		maxSeverity = done.Report.Summary.MaxSeverity
	}
	r.log.Info("gopherscope.session.end", "session_id", done.ID, "state", string(done.State),
		"duration", done.FinishedAt.Sub(done.StartedAt), "findings", findings, "max_severity", string(maxSeverity))
}

// call runs the Service and turns a panic into an error, so one session cannot end the process (RFC-0009 §5 R2).
func (r *runner) call(ctx context.Context, recipe collector.Recipe, meta Meta) (res Result) {
	defer func() {
		if v := recover(); v != nil {
			res = Result{Err: fmt.Errorf("panic: %v", v)}
		}
	}()
	return r.svc.Session(ctx, recipe, meta)
}
