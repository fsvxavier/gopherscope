// File session.go runs one collection session at a time for the whole process: it refuses a second session with ErrBusy, releases
// the slot on every outcome, isolates a panicking step, and returns what was collected when the context is cancelled (RFC-0002 §5 R8, §6; ADR-0006).

package collector

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// ErrBusy is returned by Runner.Collect when another session already runs in the process (ADR-0006, RFC-0002 §6).
var ErrBusy = errors.New("gopherscope: session already running")

// slot is the process-wide session semaphore: one token, taken without waiting, so a second session fails at once (RFC-0002 §6).
var slot = make(chan struct{}, 1)

// Runner collects a recipe in one session and implements Collector. The session state is process-wide, not per Runner.
type Runner struct{}

// New returns a Runner. It holds no state of its own, because the session slot belongs to the process (ADR-0006).
func New() *Runner { return &Runner{} }

// Busy reports whether a session is running in the process right now.
func (r *Runner) Busy() bool { return len(slot) == 1 }

// step is one profile of a recipe: its kind and the function that collects it. The run function receives the session context.
type step struct {
	kind Kind
	run  func(ctx context.Context) Raw
}

// steps turns a recipe into its steps, in the order of rc.Kinds. The cpu step uses rc.Window; every other kind is a snapshot,
// and a kind that is not a snapshot (block, mutex, trace) comes back Skipped from snapshot.
func steps(rc Recipe) []step {
	out := make([]step, 0, len(rc.Kinds))
	for _, k := range rc.Kinds {
		if k == report.KindCPU {
			out = append(out, step{kind: k, run: func(ctx context.Context) Raw { return collectCPU(ctx, rc.Window) }})
			continue
		}
		out = append(out, step{kind: k, run: func(context.Context) Raw { return snapshot(k, rc.ForceGC) }})
	}
	return out
}

// runStep runs one step. A panic in the step becomes a Skipped Raw with the panic text, so the session goes on and releases the slot.
func runStep(ctx context.Context, s step) (raw Raw) {
	defer func() {
		if p := recover(); p != nil {
			raw = Raw{Kind: s.kind, TakenAt: time.Now(), Skipped: fmt.Sprintf("panic: %v", p)}
		}
	}()
	return s.run(ctx)
}

// Collect runs the recipe as one session. If another session runs, it returns ErrBusy at once. Otherwise it runs the steps in
// order and stops before the next step when ctx is cancelled; it then returns the profiles already collected with ctx.Err().
// The session slot is released on every return, including a panic (RFC-0002 §5 R8, §6; ADR-0006).
func (r *Runner) Collect(ctx context.Context, rc Recipe) ([]Raw, error) {
	select {
	case slot <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	defer func() { <-slot }()

	var raws []Raw
	for _, s := range steps(rc) {
		if ctx.Err() != nil {
			break
		}
		raws = append(raws, runStep(ctx, s))
	}
	return raws, ctx.Err()
}
