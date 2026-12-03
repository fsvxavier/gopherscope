// File contention.go collects block and mutex profiles over one window and restores the runtime rates on every return (RFC-0002 §5 R4,
// R8; ADR-0006 §3, §8). The two profiles are accumulated since process start, so the window is the difference of two snapshots (R5).

package collector

import (
	"bytes"
	"context"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// DefaultBlockRate is the block rate of a window when the recipe does not give one: one event per 1 000 000 ns blocked, about one
// per millisecond (RFC-0002 §5 R4; ADR-0013).
const DefaultBlockRate = 1_000_000

// DefaultMutexFraction is the mutex fraction of a window when the recipe does not give one: on average one event in 100 is
// reported (RFC-0002 §5 R4; ADR-0013).
const DefaultMutexFraction = 100

// Rates are the block rate and the mutex fraction that were in effect in a window (RFC-0002 §4.1, LastRates).
type Rates struct {
	Block         int
	MutexFraction int
}

// RunnerOption configures a Runner. It is a functional option, so New keeps working with no arguments.
type RunnerOption func(*Runner)

// WithPreviousBlockRate sets the block rate that the Runner leaves after each window. The runtime has no read for the block rate
// (RFC-0002 §5 R4), so the Runner cannot keep the application's own value: it restores this one, and 0 when the option is absent.
func WithPreviousBlockRate(rate int) RunnerOption {
	return func(r *Runner) { r.prevBlock = rate }
}

// LastRates returns the block rate and the mutex fraction that were in effect in the last window of this Runner. A session
// without block or mutex leaves them at zero.
func (r *Runner) LastRates() Rates {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rates
}

// isContention reports whether k is one of the kinds of the contention window (RFC-0002 §5 R4).
func isContention(k Kind) bool { return k == report.KindBlock || k == report.KindMutex }

// contentionOf returns the contention kinds of kinds, in their order.
func contentionOf(kinds []Kind) []Kind {
	var out []Kind
	for _, k := range kinds {
		if isContention(k) {
			out = append(out, k)
		}
	}
	return out
}

// windowRates returns the rates in effect in a window of rc. A mutex fraction already set by the application (mutexBefore, not 0)
// is kept, never reduced or turned off (ADR-0006 §3); a block rate of 0 in the recipe means DefaultBlockRate.
func windowRates(rc Recipe, mutexBefore int) Rates {
	w := Rates{Block: rc.BlockRate, MutexFraction: mutexBefore}
	if w.Block == 0 {
		w.Block = DefaultBlockRate
	}
	if !hasKind(rc.Kinds, report.KindBlock) {
		w.Block = 0 // the block rate is not set for a recipe without block
	}
	if mutexBefore == 0 {
		w.MutexFraction = rc.MutexFrac
		if w.MutexFraction == 0 {
			w.MutexFraction = DefaultMutexFraction
		}
	}
	return w
}

// enableContention turns block and mutex on for a window of rc and returns the function that puts them back. On entry prev.Block
// is the block rate to restore (WithPreviousBlockRate). On return prev.MutexFraction holds the mutex fraction read before the window.
// The mutex fraction is changed only when the application had it at 0, and restored only in that case (RFC-0002 §5 R4).
// shortcut: the runtime cannot read the block rate, so the application's block rate is overwritten in the window and restored
// to WithPreviousBlockRate (0 by default); upgrade if the runtime gains a read of it (ADR-0006, gatilho (b) de "Reversibilidade e gatilhos de revisão").
func enableContention(rc Recipe, prev *Rates) (restore func()) {
	prev.MutexFraction = runtime.SetMutexProfileFraction(-1)
	w := windowRates(rc, prev.MutexFraction)
	block, mutexWas := prev.Block, prev.MutexFraction
	// Only the rates the recipe asks for are touched, so a block-only recipe leaves the mutex fraction alone (BE-F1-003 ressalva B1).
	wantBlock, mutexOn := hasKind(rc.Kinds, report.KindBlock), hasKind(rc.Kinds, report.KindMutex) && mutexWas == 0
	if mutexOn {
		runtime.SetMutexProfileFraction(w.MutexFraction)
	}
	if wantBlock {
		runtime.SetBlockProfileRate(w.Block)
	}
	return func() {
		if wantBlock {
			runtime.SetBlockProfileRate(block)
		}
		if mutexOn {
			runtime.SetMutexProfileFraction(mutexWas)
		}
	}
}

// contentionWindow collects the kinds of the contention window for rc: it turns the rates on, takes a snapshot of each kind, waits
// rc.Window or until ctx is cancelled, takes a second snapshot of each kind, and restores the rates. The restore is deferred, so it
// also runs when a snapshot panics inside the window (RFC-0002 §5 R4, R8; ADR-0006 §8).
func (r *Runner) contentionWindow(ctx context.Context, rc Recipe, kinds []Kind) []Raw {
	prev := Rates{Block: r.prevBlock}
	restore := enableContention(rc, &prev)
	defer restore()
	r.setRates(windowRates(rc, prev.MutexFraction))

	raws := make([]Raw, 0, 2*len(kinds))
	for _, k := range kinds {
		raws = append(raws, contentionSnapshot(k))
	}
	timer := time.NewTimer(rc.Window)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
	for _, k := range kinds {
		raws = append(raws, contentionSnapshot(k))
	}
	return raws
}

// contentionSnapshot reads one accumulated profile of block or mutex at this instant, in the gzip-framed debug=0 form. The profile
// counts from process start, so the window is the difference of two of these (RFC-0002 §5 R5; the difference is made in analysis).
func contentionSnapshot(kind Kind) Raw {
	r := Raw{Kind: kind, TakenAt: time.Now()}
	p := lookup(string(kind))
	if p == nil {
		r.Skipped = "profile " + string(kind) + " not available in this runtime"
		return r
	}
	var buf bytes.Buffer
	if err := write(p, &buf, 0); err != nil {
		r.Skipped = "profile " + string(kind) + ": " + err.Error()
		return r
	}
	r.Data = buf.Bytes()
	return r
}
