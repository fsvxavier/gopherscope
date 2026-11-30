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
	return r.CollectWith(ctx, rc, Hooks{})
}

// StepDone describes one step of a session once it has finished: its name "collect:<kind>" for each kind it produced, the instants
// it started and ended, and the reason it was skipped, if it was (RFC-0014 §4.1). A step with two kinds reports each of them.
type StepDone struct {
	Name    string
	Start   time.Time
	End     time.Time
	Skipped string
}

// Hooks are the callbacks of a session that CollectWith calls on the goroutine of the session. A nil hook is not called. Started runs
// once the session slot is taken, before the first step; it does not run for a recipe that is refused or a session that is busy.
// StepDone runs after each step returns, so a window has already stopped its profile when it is reported (RFC-0014 §5 R1).
type Hooks struct {
	Started  func()
	StepDone func(StepDone)
}

// CollectWith is Collect with the hooks h. The hooks run only when the session takes the slot: a recipe refused by Validate and a
// session refused with ErrBusy report nothing.
func (r *Runner) CollectWith(ctx context.Context, rc Recipe, h Hooks) ([]Raw, error) {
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
	if h.Started != nil {
		h.Started()
	}
	var raws []Raw
	for _, s := range r.plan(rc) {
		if ctx.Err() != nil {
			break
		}
		start := time.Now()
		got := runStep(ctx, s)
		end := time.Now()
		raws = append(raws, got...)
		if h.StepDone != nil {
			for _, k := range s.kinds {
				h.StepDone(StepDone{Name: "collect:" + string(k), Start: start, End: end, Skipped: skippedOf(got, k)})
			}
		}
	}
	return raws, ctx.Err()
}

// skippedOf returns the reason the raw of kind k was skipped, or "" when it was collected or absent.
func skippedOf(raws []Raw, k Kind) string {
	for _, r := range raws {
		if r.Kind == k {
			return r.Skipped
		}
	}
	return ""
}
