// File cpu_test.go tests the CPU profile step of the collector: one window, and a profile already in use by the application (RFC-0002 §5 R1, §9 T5).

package collector

import (
	"context"
	"io"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// TestCPUWindow checks that collectCPU returns a gzip-framed CPU profile that lasted at least the window (RFC-0002 §5 R1, §9 T1).
func TestCPUWindow(t *testing.T) {
	const window = 200 * time.Millisecond
	r := collectCPU(context.Background(), window)
	if r.Kind != report.KindCPU {
		t.Fatalf("Kind = %q, want cpu", r.Kind)
	}
	if r.Skipped != "" {
		t.Fatalf("Skipped = %q, want empty", r.Skipped)
	}
	if r.TakenAt.IsZero() {
		t.Error("TakenAt is zero")
	}
	if r.Duration < window {
		t.Errorf("Duration = %v, want at least %v", r.Duration, window)
	}
	assertGzipProto(t, r.Data)
}

// countStopCPU replaces stopCPU with a counter that still calls the runtime, restores it when the test ends, and returns the count.
func countStopCPU(t *testing.T) *int {
	t.Helper()
	saved := stopCPU
	n := new(int)
	stopCPU = func() {
		*n++
		saved()
	}
	t.Cleanup(func() { stopCPU = saved })
	return n
}

// TestCPUInUse checks that a CPU profile already running in the application makes the step skip with a reason, and that the
// collector does not stop the profile it did not start (RFC-0002 §5 R1, §9 T5; ADR-0006).
func TestCPUInUse(t *testing.T) {
	if err := pprof.StartCPUProfile(io.Discard); err != nil {
		t.Fatalf("StartCPUProfile de fora: %v", err)
	}
	defer pprof.StopCPUProfile()
	stops := countStopCPU(t)

	r := collectCPU(context.Background(), 50*time.Millisecond)
	if *stops != 0 {
		t.Fatalf("stopCPU called %d times, want 0 when the profile was not started", *stops)
	}
	if r.Kind != report.KindCPU {
		t.Errorf("Kind = %q, want cpu", r.Kind)
	}
	if r.Skipped != "cpu profile already in use" {
		t.Fatalf("Skipped = %q, want %q", r.Skipped, "cpu profile already in use")
	}
	if len(r.Data) != 0 {
		t.Errorf("Data has %d bytes, want none when skipped", len(r.Data))
	}
	if err := pprof.StartCPUProfile(io.Discard); err == nil {
		pprof.StopCPUProfile()
		t.Fatal("the outside profile was stopped by collectCPU, want it still running")
	}
}
