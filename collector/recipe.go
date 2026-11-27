// File recipe.go holds the named recipes of PRJ-04 §4, their validation, and the order of the steps of a session (RFC-0002 §5 R5-R7;
// ADR-0006 §6, §7; ADR-0008 §6).

package collector

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// ErrRecipe is wrapped by Recipe.Validate when a recipe is not valid (RFC-0002 §4.1).
var ErrRecipe = errors.New("gopherscope: invalid recipe")

// recipeWindow and recipeGap are the defaults of every named recipe (RFC-0002 §5 R7).
const (
	recipeWindow = 30 * time.Second
	recipeGap    = 60 * time.Second
	// traceWindow is the trace window of gc-latency and full (RFC-0008 §5 R6, default 5 s, ADR-0013).
	traceWindow = 5 * time.Second
	// marginDuration is added to MaxDuration for the snapshots and the cleanup after the last timed step.
	marginDuration = 5 * time.Second
)

// builtin returns the seven recipes of PRJ-04 §4 in their order. It builds new slices on each call, so no caller can change another
// call's recipe.
func builtin() []Recipe {
	return []Recipe{
		{Name: "cpu-high", Window: recipeWindow, Kinds: []Kind{report.KindCPU}},
		{Name: "memory-growth", Window: recipeWindow, Kinds: []Kind{report.KindHeap, report.KindAllocs},
			Pair: []Kind{report.KindHeap}, PairGap: recipeGap, ForceGC: true},
		{Name: "latency-low-cpu", Window: recipeWindow, Kinds: []Kind{report.KindBlock, report.KindMutex, report.KindGoroutine}},
		{Name: "gc-latency", Window: recipeWindow, Kinds: []Kind{report.KindAllocs, report.KindTrace}, TraceWindow: traceWindow},
		{Name: "goroutine-growth", Window: recipeWindow, Kinds: []Kind{report.KindGoroutineLeak, report.KindGoroutine},
			Pair: []Kind{report.KindGoroutine}, PairGap: recipeGap},
		{Name: "stuck", Window: recipeWindow, Kinds: []Kind{report.KindGoroutine}},
		{Name: "full", Window: recipeWindow, Kinds: []Kind{report.KindCPU, report.KindHeap, report.KindAllocs, report.KindBlock,
			report.KindMutex, report.KindGoroutine, report.KindGoroutineLeak, report.KindThreadCreate, report.KindTrace},
			Pair: []Kind{report.KindHeap, report.KindGoroutine}, PairGap: recipeGap, TraceWindow: traceWindow},
	}
}

// Named returns the recipe of PRJ-04 §4 with the given name and reports whether it exists (RFC-0002 §5 R7).
func Named(name string) (Recipe, bool) {
	for _, r := range builtin() {
		if r.Name == name {
			return r, true
		}
	}
	return Recipe{}, false
}

// Names returns the seven recipe names in the order of PRJ-04 §4, the order the page shows them.
func Names() []string {
	var out []string
	for _, r := range builtin() {
		out = append(out, r.Name)
	}
	return out
}

// Validate reports whether r can be collected. Durations and rates must not be negative; a pair needs a gap and its kinds must be
// among Kinds; every kind must be one of the nine of PRJ-04 §1. The error wraps ErrRecipe (RFC-0002 §4.1, §5 R5).
func (r Recipe) Validate() error {
	switch {
	case r.Window < 0:
		return fmt.Errorf("%w: window %v is negative", ErrRecipe, r.Window)
	case r.PairGap < 0:
		return fmt.Errorf("%w: pair gap %v is negative", ErrRecipe, r.PairGap)
	case r.BlockRate < 0 || r.MutexFrac < 0:
		return fmt.Errorf("%w: block rate %d or mutex fraction %d is negative", ErrRecipe, r.BlockRate, r.MutexFrac)
	case len(r.Pair) > 0 && r.PairGap <= 0:
		return fmt.Errorf("%w: a pair needs a positive gap", ErrRecipe)
	case r.TraceWindow < 0:
		return fmt.Errorf("%w: trace window %v is negative", ErrRecipe, r.TraceWindow)
	case hasKind(r.Kinds, report.KindTrace) && !r.RecentTrace && r.TraceWindow == 0:
		return fmt.Errorf("%w: a trace needs a window or RecentTrace", ErrRecipe)
	}
	for _, k := range r.Kinds {
		if !knownKind(k) {
			return fmt.Errorf("%w: unknown kind %q", ErrRecipe, k)
		}
	}
	for _, k := range r.Pair {
		if !hasKind(r.Kinds, k) {
			return fmt.Errorf("%w: pair kind %q is not in Kinds", ErrRecipe, k)
		}
	}
	return nil
}

// knownKind reports whether k is one of the nine kinds of PRJ-04 §1. report.Kind.valid is not exported, so the list is repeated here.
func knownKind(k Kind) bool {
	switch k {
	case report.KindCPU, report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindGoroutineLeak,
		report.KindBlock, report.KindMutex, report.KindThreadCreate, report.KindTrace:
		return true
	}
	return false
}

// hasKind reports whether k is in kinds.
func hasKind(kinds []Kind, k Kind) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}

// MaxDuration is an upper bound of the time a session of r takes: the longer of the window and the pair gap, plus a margin for the
// snapshots and the cleanup (RFC-0002 §5 R7).
func (r Recipe) MaxDuration() time.Duration {
	d := r.Window
	if r.PairGap > d {
		d = r.PairGap
	}
	return d + marginDuration
}

// isWindow reports whether k is collected in the window: cpu, block and mutex (RFC-0002 §5 R6).
func isWindow(k Kind) bool { return k == report.KindCPU || isContention(k) }

// plan turns rc into the steps of one session, in the order of RFC-0002 §5 R6: the first snapshots of the pair; the window, with cpu,
// block and mutex together; the second snapshots of the pair, once PairGap has passed since the first; the other snapshots; and
// goroutineleak last, because it is the most expensive (ADR-0008 §6). The pair subtraction is not done here (R5). A Runner is needed
// because the window is a method of it.
func (r *Runner) plan(rc Recipe) []step {
	var out []step
	var first time.Time // when the first snapshots of the pair were taken; set by the first pair step, read by the second
	if len(rc.Pair) > 0 {
		out = append(out, step{kinds: rc.Pair, run: func(context.Context) []Raw {
			first = time.Now()
			return snapshots(rc.Pair, rc.ForceGC)
		}})
	}
	var window []Kind
	for _, k := range rc.Kinds {
		if isWindow(k) {
			window = append(window, k)
		}
	}
	if len(window) > 0 {
		out = append(out, step{kinds: window, run: func(ctx context.Context) []Raw { return r.window(ctx, rc, window) }})
	}
	if len(rc.Pair) > 0 {
		out = append(out, step{kinds: rc.Pair, run: func(ctx context.Context) []Raw {
			if wait := time.Until(first.Add(rc.PairGap)); wait > 0 {
				timer := time.NewTimer(wait)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return nil
				}
			}
			return snapshots(rc.Pair, rc.ForceGC)
		}})
	}
	leak := false
	for _, k := range rc.Kinds {
		switch {
		case isWindow(k) || hasKind(rc.Pair, k):
		case k == report.KindGoroutineLeak:
			leak = true
		case k == report.KindTrace:
			out = append(out, traceStep(rc))
		default:
			out = append(out, oneStep(k, rc.ForceGC))
		}
	}
	if leak {
		out = append(out, oneStep(report.KindGoroutineLeak, rc.ForceGC))
	}
	return out
}

// oneStep is the step of a kind outside the pair and the window: a snapshot. The trace has its own step (traceStep).
func oneStep(k Kind, forceGC bool) step {
	return step{kinds: []Kind{k}, run: func(context.Context) []Raw { return []Raw{snapshot(k, forceGC)} }}
}

// snapshots reads one snapshot of each kind of kinds, in order.
func snapshots(kinds []Kind, forceGC bool) []Raw {
	raws := make([]Raw, 0, len(kinds))
	for _, k := range kinds {
		raws = append(raws, snapshot(k, forceGC))
	}
	return raws
}

// window runs the window step of rc for kinds, which are cpu, block and mutex in the order of rc.Kinds. With contention kinds only it
// is contentionWindow; with cpu only it is collectCPU. With both, the cpu profile runs in its own goroutine for the same window, so
// both end together (RFC-0002 §5 R6). A panic in the cpu goroutine becomes a Skipped cpu raw, because a goroutine's panic is not
// caught by runStep. The wait for the cpu goroutine is deferred, so it also ends when the contention window panics.
func (r *Runner) window(ctx context.Context, rc Recipe, kinds []Kind) []Raw {
	contention := contentionOf(kinds)
	if !hasKind(kinds, report.KindCPU) {
		return r.contentionWindow(ctx, rc, contention)
	}
	if len(contention) == 0 {
		return []Raw{collectCPU(ctx, rc.Window)}
	}
	var cpu Raw
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if p := recover(); p != nil {
				cpu = Raw{Kind: report.KindCPU, TakenAt: time.Now(), Skipped: fmt.Sprintf("panic: %v", p)}
			}
		}()
		cpu = collectCPU(ctx, rc.Window)
	}()
	defer func() { <-done }()
	raws := r.contentionWindow(ctx, rc, contention)
	<-done
	return append([]Raw{cpu}, raws...)
}
