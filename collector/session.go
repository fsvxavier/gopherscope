// File session.go runs one collection session at a time for the whole process: it refuses a second session with ErrBusy, releases
// the slot on every outcome, isolates a panicking step, and returns what was collected when the context is cancelled (RFC-0002 §5 R8, §6; ADR-0006).

package collector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrBusy is returned by Runner.Collect when another session already runs in the process (ADR-0006, RFC-0002 §6).
var ErrBusy = errors.New("gopherscope: session already running")

// slot is the process-wide session semaphore: one token, taken without waiting, so a second session fails at once (RFC-0002 §6).
var slot = make(chan struct{}, 1)

// Runner collects a recipe in one session and implements Collector. The session slot is process-wide; the rates and the
// block rate to restore belong to the Runner.
type Runner struct {
	prevBlock int // block rate left after a window, set by WithPreviousBlockRate; 0 by default (RFC-0002 §5 R4)

	mu    sync.Mutex
	rates Rates // rates in effect in the last window of this Runner
}

// New returns a Runner configured by opts. Without options the block rate is restored to 0 after a window (RFC-0002 §5 R4).
func New(opts ...RunnerOption) *Runner {
	r := &Runner{}
	for _, o := range opts {
		o(r)
	}
	return r
}

// Busy reports whether a session is running in the process right now.
func (r *Runner) Busy() bool { return len(slot) == 1 }

// step is one unit of a recipe: the kinds it produces and the function that collects them. The run function receives the session
// context. A step produces one Raw, except the contention window, which produces two snapshots of each of its kinds (RFC-0002 §5 R4).
type step struct {
	kinds []Kind
	run   func(ctx context.Context) []Raw
}

// runStep runs one step. A panic in the step becomes a Skipped Raw per kind of the step, with the panic text, so the session goes
// on and releases the slot.
func runStep(ctx context.Context, s step) (raws []Raw) {
	defer func() {
		if p := recover(); p != nil {
			raws = nil
			for _, k := range s.kinds {
				raws = append(raws, Raw{Kind: k, TakenAt: time.Now(), Skipped: fmt.Sprintf("panic: %v", p)})
			}
		}
	}()
	return s.run(ctx)
}

// setRates records the rates of the window for LastRates.
func (r *Runner) setRates(rates Rates) {
	r.mu.Lock()
	r.rates = rates
	r.mu.Unlock()
}

// Collect runs the recipe as one session. A recipe that does not pass Validate is refused with an error that wraps ErrRecipe, before
// the slot is taken and before any rate is touched (RFC-0002 §4.1, §5 R5). If another session runs, it returns ErrBusy at once. Otherwise it runs the steps in
// order and stops before the next step when ctx is cancelled; it then returns the profiles already collected with ctx.Err().
// The session slot is released on every return, including a panic (RFC-0002 §5 R8, §6; ADR-0006).
func (r *Runner) Collect(ctx context.Context, rc Recipe) ([]Raw, error) {
	if err := rc.Validate(); err != nil {
		return nil, err
	}
	select {
	case slot <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	defer func() { <-slot }()

	r.setRates(Rates{})
	var raws []Raw
	for _, s := range r.plan(rc) {
		if ctx.Err() != nil {
			break
		}
		raws = append(raws, runStep(ctx, s)...)
	}
	return raws, ctx.Err()
}
