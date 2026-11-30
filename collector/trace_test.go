// File trace_test.go tests the execution trace step of the collector: one window, cancellation, the trace already in use, the recipes that
// carry it, and its place in the order of a session (RFC-0008 §5 R6, §6, §9 T6; RFC-0002 §5 R6).

package collector

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"runtime/trace"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// TestTraceWindow checks that collectTrace returns a trace that lasted the window and that tracex.Summarize reads (RFC-0008 §9 T1).
func TestTraceWindow(t *testing.T) {
	const window = 200 * time.Millisecond
	r := collectTrace(context.Background(), window)
	if r.Kind != report.KindTrace {
		t.Fatalf("Kind = %q, want trace", r.Kind)
	}
	if r.Skipped != "" {
		t.Fatalf("Skipped = %q, want empty", r.Skipped)
	}
	if r.Duration < window {
		t.Errorf("Duration = %v, want at least %v", r.Duration, window)
	}
	if len(r.Data) == 0 {
		t.Fatal("Data is empty")
	}
	if _, err := tracex.Summarize(context.Background(), bytes.NewReader(r.Data)); err != nil {
		t.Fatalf("tracex.Summarize: %v", err)
	}
}

// TestTraceInUse checks that a trace the application already runs makes the step skip with a reason, and that the collector does not
// stop it (RFC-0008 §6).
func TestTraceInUse(t *testing.T) {
	if err := trace.Start(io.Discard); err != nil {
		t.Fatalf("trace.Start from outside: %v", err)
	}
	defer trace.Stop()
	r := collectTrace(context.Background(), 50*time.Millisecond)
	if r.Skipped != "execution trace already in use" {
		t.Fatalf("Skipped = %q, want the reason", r.Skipped)
	}
	if len(r.Data) != 0 {
		t.Errorf("Data has %d bytes, want none", len(r.Data))
	}
	if !trace.IsEnabled() {
		t.Error("the application trace was stopped by the collector")
	}
}

// TestTraceStopsOnCancel checks that cancelling the context ends the window early, keeps what was written, and stops the trace
// (ADR-0006: no trace left running).
func TestTraceStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	r := collectTrace(ctx, 10*time.Second)
	if took := time.Since(start); took >= time.Second {
		t.Fatalf("took %v, want the cancelled window to end before 1s", took)
	}
	if trace.IsEnabled() {
		t.Fatal("trace still enabled after the cancelled window")
	}
	if len(r.Data) == 0 {
		t.Error("Data is empty, want the part written before the cancellation")
	}
}

// TestRecipeGCLatency checks that gc-latency and full carry the trace with a 5 s window, and that the trace comes last of full's kinds
// (RFC-0002 §5 R6; RFC-0008 §5 R6).
func TestRecipeGCLatency(t *testing.T) {
	gc, ok := Named("gc-latency")
	if !ok {
		t.Fatal("gc-latency not found")
	}
	if !sameKinds(gc.Kinds, []Kind{report.KindAllocs, report.KindTrace}) || gc.TraceWindow != 5*time.Second {
		t.Fatalf("gc-latency = %v window %v, want [allocs trace] and 5s", gc.Kinds, gc.TraceWindow)
	}
	full, _ := Named("full")
	if full.Kinds[len(full.Kinds)-1] != report.KindTrace || full.TraceWindow != 5*time.Second {
		t.Fatalf("full kinds = %v, trace window %v; want trace last and 5s", full.Kinds, full.TraceWindow)
	}
}

// TestStepOrder checks that the trace step starts after the CPU step ends, so the two never share a window (PRJ-12 §2 V11).
func TestStepOrder(t *testing.T) {
	rc := Recipe{Name: "order", Window: 100 * time.Millisecond, TraceWindow: 100 * time.Millisecond,
		Kinds: []Kind{report.KindCPU, report.KindTrace}}
	raws, err := New().Collect(context.Background(), rc)
	if err != nil || len(raws) != 2 {
		t.Fatalf("Collect = %d raws, err %v; want 2 raws", len(raws), err)
	}
	cpu, tr := raws[0], raws[1]
	if cpu.Kind != report.KindCPU || tr.Kind != report.KindTrace {
		t.Fatalf("kinds = %v, %v; want cpu, trace", cpu.Kind, tr.Kind)
	}
	if tr.TakenAt.Before(cpu.TakenAt.Add(cpu.Duration)) {
		t.Errorf("trace started at %v, before the cpu window ended at %v", tr.TakenAt, cpu.TakenAt.Add(cpu.Duration))
	}
}

// TestNoFlightByDefault checks that a Runner without the option creates no flight recorder and starts no goroutine (ADR-0006).
func TestNoFlightByDefault(t *testing.T) {
	before := runtime.NumGoroutine()
	_ = New()
	if currentFlight() != nil {
		t.Fatal("a flight recorder exists without WithFlightRecorder")
	}
	if n := runtime.NumGoroutine(); n != before {
		t.Fatalf("NumGoroutine = %d, want %d", n, before)
	}
}

// TestRecentTraceWithoutFlight checks that a recipe that asks for the recent trace without a recorder skips the step (RFC-0008 §5 R6).
func TestRecentTraceWithoutFlight(t *testing.T) {
	raws := runStep(context.Background(), traceStep(Recipe{RecentTrace: true}))
	if len(raws) != 1 || raws[0].Kind != report.KindTrace || raws[0].Skipped != "flight recorder not enabled" {
		t.Fatalf("raws = %+v, want the trace skipped with the reason", raws)
	}
}

// TestRecentTraceUsesFlight checks that the recent trace is a snapshot of the recorder and not a new window (RFC-0008 §5 R6).
func TestRecentTraceUsesFlight(t *testing.T) {
	startFlight(t)
	load(t, 300*time.Millisecond)
	start := time.Now()
	raws := runStep(context.Background(), traceStep(Recipe{RecentTrace: true}))
	if took := time.Since(start); took >= 500*time.Millisecond {
		t.Errorf("took %v, want a snapshot below 500ms", took)
	}
	if len(raws) != 1 || raws[0].Skipped != "" || len(raws[0].Data) == 0 {
		t.Fatalf("raws = %+v, want trace data from the flight", raws)
	}
	if _, err := tracex.Summarize(context.Background(), bytes.NewReader(raws[0].Data)); err != nil {
		t.Fatalf("tracex.Summarize: %v", err)
	}
}

// TestTraceWindowNegative checks that a negative trace window is refused and that a trace recipe needs one (RFC-0002 §4.1).
func TestTraceWindowNegative(t *testing.T) {
	if err := (Recipe{TraceWindow: -time.Second}).Validate(); !errors.Is(err, ErrRecipe) {
		t.Errorf("negative TraceWindow: err = %v, want ErrRecipe", err)
	}
	if err := (Recipe{Kinds: []Kind{report.KindTrace}}).Validate(); !errors.Is(err, ErrRecipe) {
		t.Errorf("trace without TraceWindow: err = %v, want ErrRecipe", err)
	}
	if err := (Recipe{Kinds: []Kind{report.KindTrace}, RecentTrace: true}).Validate(); err != nil {
		t.Errorf("trace with RecentTrace: err = %v, want nil", err)
	}
}

// TestFlightThenWindow checks what the runtime does with a trace window while a flight recorder is on: the runtime allows both at once
// (go doc runtime/trace.FlightRecorder.Start, go1.26.0 and go1.27.4), so the window records and the step is not Skipped (RFC-0008 §9 T6).
func TestFlightThenWindow(t *testing.T) {
	startFlight(t)
	r := collectTrace(context.Background(), 100*time.Millisecond)
	if r.Skipped != "" || len(r.Data) == 0 {
		t.Fatalf("Skipped = %q with %d bytes, want the window recorded beside the flight recorder", r.Skipped, len(r.Data))
	}
	if _, err := tracex.Summarize(context.Background(), bytes.NewReader(r.Data)); err != nil {
		t.Fatalf("tracex.Summarize: %v", err)
	}
}
