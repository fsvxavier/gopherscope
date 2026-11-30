// File session_test.go tests the process-wide session of the collector: one session at a time, release after every outcome, and
// cancellation (RFC-0002 §5 R8, §6, §9 T4, T7; ADR-0006).

package collector

import (
	"context"
	"errors"
	"io"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// waitUntil polls cond every millisecond until it holds or the deadline passes, and fails the test on timeout.
// It only sets up a test; it is never the mechanism a correctness check relies on.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestBusy checks that a second session started while one runs gets ErrBusy at once, without waiting (RFC-0002 §6, §9 T4).
func TestBusy(t *testing.T) {
	r := New()
	done := make(chan error, 1)
	go func() {
		_, err := r.Collect(context.Background(), Recipe{Window: time.Second, Kinds: []Kind{report.KindCPU}})
		done <- err
	}()
	waitUntil(t, "the first session to start", r.Busy)

	start := time.Now()
	_, err := r.Collect(context.Background(), Recipe{Kinds: []Kind{report.KindHeap}})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("second Collect err = %v, want ErrBusy", err)
	}
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond {
		t.Fatalf("second Collect took %v, want it to fail at once", elapsed)
	}
	if err := <-done; err != nil {
		t.Fatalf("first Collect err = %v, want nil", err)
	}
}

// TestBusyReleased checks that the session is released after a normal run, a cancelled run and a step that panics, and that
// a new session works afterwards (RFC-0002 §6; ADR-0006).
func TestBusyReleased(t *testing.T) {
	r := New()
	ctx := context.Background()

	if _, err := r.Collect(ctx, Recipe{Window: 10 * time.Millisecond, Kinds: []Kind{report.KindCPU}}); err != nil {
		t.Fatalf("normal Collect err = %v", err)
	}
	if r.Busy() {
		t.Fatal("Busy() after a normal run, want false")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Collect(cancelled, Recipe{Window: time.Second, Kinds: []Kind{report.KindCPU}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Collect err = %v, want context.Canceled", err)
	}
	if r.Busy() {
		t.Fatal("Busy() after a cancelled run, want false")
	}

	saved := lookup
	lookup = func(string) *pprof.Profile { panic("boom") }
	raws, err := r.Collect(ctx, Recipe{Kinds: []Kind{report.KindHeap}})
	lookup = saved
	if err != nil {
		t.Fatalf("panicking Collect err = %v, want nil", err)
	}
	if len(raws) != 1 || raws[0].Skipped != "panic: boom" {
		t.Fatalf("panicking step = %+v, want Skipped %q", raws, "panic: boom")
	}
	if r.Busy() {
		t.Fatal("Busy() after a panicking step, want false")
	}

	if _, err := r.Collect(ctx, Recipe{Window: 10 * time.Millisecond, Kinds: []Kind{report.KindCPU}}); err != nil {
		t.Fatalf("Collect after release err = %v", err)
	}
}

// TestCancel checks that cancelling in the middle of a 10 s window returns in under 1 s with context.Canceled and with the
// profiles already collected (RFC-0002 §5 R8, §9 T7).
func TestCancel(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(200*time.Millisecond, cancel)
	defer timer.Stop()

	start := time.Now()
	raws, err := New().Collect(ctx, Recipe{Window: 10 * time.Second, Kinds: []Kind{report.KindCPU, report.KindHeap}})
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Fatalf("Collect returned after %v, want under 1s", elapsed)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(raws) != 1 || raws[0].Kind != report.KindCPU {
		t.Fatalf("raws = %+v, want the cpu profile already collected", raws)
	}
	assertGzipProto(t, raws[0].Data)
	waitUntil(t, "no goroutine left from the session", func() bool { return runtime.NumGoroutine() <= before })
}

// TestCPUInUseSession checks that a CPU profile already running in the application does not end the session: the cpu step
// is Skipped with its reason and the heap step after it still runs (RFC-0002 §5 R1, §9 T5).
func TestCPUInUseSession(t *testing.T) {
	if err := pprof.StartCPUProfile(io.Discard); err != nil {
		t.Fatalf("StartCPUProfile de fora: %v", err)
	}
	defer pprof.StopCPUProfile()

	raws, err := New().Collect(context.Background(), Recipe{Window: 50 * time.Millisecond, Kinds: []Kind{report.KindCPU, report.KindHeap}})
	if err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	if len(raws) != 2 {
		t.Fatalf("got %d raws, want 2", len(raws))
	}
	if raws[0].Kind != report.KindCPU || raws[0].Skipped != "cpu profile already in use" {
		t.Fatalf("cpu step = %+v, want Skipped %q", raws[0], "cpu profile already in use")
	}
	if raws[1].Kind != report.KindHeap || raws[1].Skipped != "" {
		t.Fatalf("heap step = %+v, want collected", raws[1])
	}
	assertGzipProto(t, raws[1].Data)
}

// TestCancelStopsCPU checks that after a cancelled session the CPU profiler is stopped exactly once and a new one can start
// (RFC-0002 §5 R8).
func TestCancelStopsCPU(t *testing.T) {
	stops := countStopCPU(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(50*time.Millisecond, cancel)
	defer timer.Stop()

	if _, err := New().Collect(ctx, Recipe{Window: 10 * time.Second, Kinds: []Kind{report.KindCPU}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if *stops != 1 {
		t.Fatalf("stopCPU called %d times, want 1", *stops)
	}
	if err := pprof.StartCPUProfile(io.Discard); err != nil {
		t.Fatalf("StartCPUProfile after cancel: %v, want the profiler off", err)
	}
	pprof.StopCPUProfile()
}

// TestBusyTwoRunners checks that the session slot belongs to the process: a second Runner is refused while the first one
// runs, and Busy reports it on both (RFC-0002 §6; ADR-0006).
func TestBusyTwoRunners(t *testing.T) {
	a, b := New(), New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := a.Collect(ctx, Recipe{Window: 10 * time.Second, Kinds: []Kind{report.KindCPU}})
		done <- err
	}()
	waitUntil(t, "the first Runner to start", a.Busy)

	if !b.Busy() {
		t.Fatal("b.Busy() = false while a session of another Runner runs, want true")
	}
	if _, err := b.Collect(context.Background(), Recipe{Kinds: []Kind{report.KindHeap}}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second Runner err = %v, want ErrBusy", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("first Runner err = %v, want context.Canceled", err)
	}
	if b.Busy() {
		t.Fatal("Busy() after the first Runner ended, want false")
	}
}
