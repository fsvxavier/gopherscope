// File boundary_test.go fixes the limits of the trace rules that the mutation gate (BE-F4-008, ADR-0019) found alive: the equal
// assist share of GC, the note of a partial trace, the edges of the parallelism rule (a zero duration, no processors, a zero
// blocked time, a tie between two synchronization points) and the origin test of the user code.

package rt

import (
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/tracex"
)

// TestGCAssistThresholdExact: an assist share equal to rt.gc_assist_share (0.05, 500 ms of 10 s) does not report; one nanosecond
// more does (strict limit, RFC-0008 §5 R1).
func TestGCAssistThresholdExact(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := gcFindings(gcSummary(10*time.Second, 0, 500*time.Millisecond), nil, th); len(fs) != 0 {
		t.Errorf("assist share 0.05: findings = %d; want none", len(fs))
	}
	if fs := gcFindings(gcSummary(10*time.Second, 0, 500*time.Millisecond+time.Nanosecond), nil, th); len(fs) != 1 {
		t.Errorf("assist share above 0.05: findings = %d; want 1", len(fs))
	}
}

// TestGCPartialTraceNoteKept: a trace read in part keeps the warning of the reader in the note of the time evidence, next to the
// note of the missing allocation profile, so the reader sees why the value may be low.
func TestGCPartialTraceNoteKept(t *testing.T) {
	s := gcSummary(10*time.Second, 2*time.Second, 0)
	s.Partial, s.Warning = true, "trace read stopped at trace.max_trace_bytes (1 bytes)"
	fs := gcFindings(s, nil, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("partial: findings = %d; want 1", len(fs))
	}
	if note := fs[0].Evidence[0].Note; !strings.Contains(note, "trace read in part") {
		t.Errorf("note = %q; want the partial-trace warning", note)
	}
}

// TestParallelZeroDuration: a summary with no duration gives no finding, even with a synchronization point in the program.
func TestParallelZeroDuration(t *testing.T) {
	s := &tracex.Summary{Duration: 0, Procs: 8, ProcBusy: 0, TopWaits: []tracex.Wait{serialWait("sync", 5*time.Second)}}
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("zero duration: findings = %d; want none", len(fs))
	}
}

// TestParallelNoProcessors: a summary with no processors gives no finding: the use would be a division by zero.
func TestParallelNoProcessors(t *testing.T) {
	s := &tracex.Summary{Duration: 10 * time.Second, Procs: 0, ProcBusy: 0, TopWaits: []tracex.Wait{serialWait("sync", 5*time.Second)}}
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("no processors: findings = %d; want none", len(fs))
	}
}

// TestParallelZeroBlocked: a synchronization point that holds no time (total 0) gives no finding, with no division by zero.
func TestParallelZeroBlocked(t *testing.T) {
	s := parallelSummary(12*time.Second, serialWait("sync", 0))
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("zero blocked time: findings = %d; want none", len(fs))
	}
}

// TestParallelTieKeepsFirst: with conc.parallel_wait_share lowered to 0.2, two synchronization points with equal shares tie; the
// finding names the first of them in the trace, and a later tie does not replace it.
func TestParallelTieKeepsFirst(t *testing.T) {
	th := detector.DefaultThresholds()
	th["conc.parallel_wait_share"] = 0.2
	wait := func(fn string) tracex.Wait {
		return tracex.Wait{Reason: "sync", Total: 3 * time.Second, Count: 1, Stack: []tracex.Frame{
			{Function: "sync.(*Mutex).Lock", File: "mutex.go", Line: 80},
			{Function: "example.com/app/" + fn, File: fn + ".go", Line: 1},
		}}
	}
	s := parallelSummary(12*time.Second, wait("first"), wait("second"))
	fs := parallelFindings(s, user, program, th)
	if len(fs) != 1 {
		t.Fatalf("tie: findings = %d; want 1", len(fs))
	}
	if fn := fs[0].Location.Function; !strings.HasSuffix(fn, "/first") {
		t.Errorf("tie: location = %q; want the first synchronization point", fn)
	}
}

// TestOriginUser: a function of the main module is user code, and a runtime or dependency function is not user code.
func TestOriginUser(t *testing.T) {
	b, err := analysis.Load(nil, analysis.Meta{}, analysis.Options{MainModule: "example.com/app"})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{
		"example.com/app/serial.work": true,
		"runtime.gopark":              false,
		"example.com/lib.Helper":      false,
	}
	for fn, want := range cases {
		if got := originUser(b)(fn); got != want {
			t.Errorf("originUser(%s) = %v, want %v", fn, got, want)
		}
	}
	// originProgram is the complement of the runtime: a dependency is program code, the runtime is not.
	for fn, want := range map[string]bool{"example.com/lib.Helper": true, "runtime.gopark": false} {
		if got := originProgram(b)(fn); got != want {
			t.Errorf("originProgram(%s) = %v, want %v", fn, got, want)
		}
	}
}
