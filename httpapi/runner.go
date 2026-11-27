// File runner.go runs a collection session in a goroutine of its own, not tied to the request that started it, and writes the
// result to the store (RFC-0009 §5 R2, ADR-0006). The runner owns that goroutine: Wait waits for it and Cancel stops it.

package httpapi

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// sessionMargin is added to the window and the pair gap for the snapshots and the cleanup (RFC-0009 §5 R2).
const sessionMargin = 30 * time.Second

// runner starts sessions in the background. It keeps one goroutine per running session and no other.
type runner struct {
	svc   Service
	store Store
	busy  func() bool // optional: reports a session running in the process; Start refuses at once when it does

	wg      sync.WaitGroup
	mu      sync.Mutex
	cancels map[string]context.CancelFunc // running sessions only
}

// newRunner returns a runner that runs sessions with svc, keeps them in store and asks busy before it starts one.
func newRunner(svc Service, store Store, busy func() bool) *runner {
	return &runner{svc: svc, store: store, busy: busy, cancels: map[string]context.CancelFunc{}}
}

// Start begins a session and returns its identifier at once, while the session runs in its own goroutine. When busy reports a
// session running, it returns collector.ErrBusy and creates no entry. The context of the session expires after
// recipe.Window + recipe.PairGap + sessionMargin, a bound that is never shorter than the session needs.
func (r *runner) Start(recipe collector.Recipe, meta Meta) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	// The check and the registration share one critical section, so two concurrent starts cannot both pass it.
	r.mu.Lock()
	if len(r.cancels) > 0 || (r.busy != nil && r.busy()) {
		r.mu.Unlock()
		return "", collector.ErrBusy
	}
	meta.ID = id
	ctx, cancel := context.WithTimeout(context.Background(), recipe.Window+recipe.PairGap+sessionMargin)
	start := &Entry{ID: id, State: report.StateCollecting, Recipe: recipe.Name, Actor: meta.Actor, StartedAt: time.Now()}
	r.cancels[id] = cancel
	r.mu.Unlock()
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
// as a new Entry, so a reader of the collecting entry never sees it change. Only then does it leave the running set.
func (r *runner) run(ctx context.Context, cancel context.CancelFunc, start *Entry, recipe collector.Recipe, meta Meta) {
	defer r.wg.Done()
	res := r.call(ctx, recipe, meta)
	done := *start
	done.FinishedAt = time.Now()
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
	r.store.Put(&done)
	r.mu.Lock()
	delete(r.cancels, start.ID)
	r.mu.Unlock()
	cancel()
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
