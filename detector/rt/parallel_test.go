// File parallel_test.go checks conc.low_parallelism (RFC-0008 §5 R3) on synthetic summaries: the firing of a serial program, the idle
// service with no dominant wait, a dominant wait with no user frame, and the exact thresholds.

package rt

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// user marks the functions of the example module as user code, as the session does with the main module.
func user(fn string) bool {
	return len(fn) >= len("example.com/app/") && fn[:len("example.com/app/")] == "example.com/app/"
}

// program marks the code of the example module and the standard library as program code, and the runtime as its own.
func program(fn string) bool { return !strings.HasPrefix(fn, "runtime.") }

// serialWait is a wait of the given reason and total whose innermost frame is serial.work in the example module.
func serialWait(reason string, total time.Duration) tracex.Wait {
	return tracex.Wait{Reason: reason, Total: total, Count: 1, Stack: []tracex.Frame{
		{Function: "sync.(*Mutex).Lock", File: "mutex.go", Line: 80},
		{Function: "example.com/app/serial.work", File: "serial.go", Line: 42},
	}}
}

// parallelSummary is 10 s on 8 processors with busy time busy, and the waits of the program.
func parallelSummary(busy time.Duration, waits ...tracex.Wait) *tracex.Summary {
	return &tracex.Summary{Duration: 10 * time.Second, Procs: 8, ProcBusy: busy, TopWaits: waits}
}

// TestParallelDispara: 8 processors, 12 s busy over 10 s is a use of 0.15, below 0.30; a mutex in serial.work holds 7 of the 10 s
// blocked (70%), above 0.50. The finding is low, located at serial.work with the confidence low.
func TestParallelDispara(t *testing.T) {
	s := parallelSummary(12*time.Second, serialWait("sync", 7*time.Second),
		tracex.Wait{Reason: "sleep", Total: 3 * time.Second, Stack: []tracex.Frame{{Function: "time.Sleep", File: "time.go", Line: 1}}})
	fs := parallelFindings(s, user, program, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("findings = %d; want 1", len(fs))
	}
	f := fs[0]
	if f.Location.Function != "example.com/app/serial.work" || f.Location.Line != 42 || f.Confidence != report.ConfidenceLow {
		t.Errorf("location %+v, confidence %s; want serial.work line 42, low", f.Location, f.Confidence)
	}
	if e, ok := findEvidence(f, "utilization"); !ok || e.Value != 0.15 {
		t.Errorf("utilization = %+v; want 0.15", e)
	}
	if e, ok := findEvidence(f, "wait_share"); !ok || e.Value != 0.7 {
		t.Errorf("wait_share = %+v; want 0.7", e)
	}
	if f.Evidence[0].Metric != "idle_share" || f.Evidence[0].Value != 0.85 {
		t.Errorf("first evidence = %+v; want idle_share 0.85", f.Evidence[0])
	}
}

// TestIdleNoFinding: an idle service has a low use, but its waits are a network read and a timer, not a synchronization point, so
// the rule does not fire (RFC-0008 §5 R3, the second condition).
func TestIdleNoFinding(t *testing.T) {
	s := parallelSummary(200*time.Millisecond,
		tracex.Wait{Reason: "network", Total: 9 * time.Second, Stack: []tracex.Frame{{Function: "example.com/app/serial.work", File: "s.go", Line: 1}}},
		tracex.Wait{Reason: "sleep", Total: time.Second, Stack: []tracex.Frame{{Function: "example.com/app/serial.work", File: "s.go", Line: 2}}})
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("idle: findings = %v; want none", fs)
	}
}

// TestParallelNoUserFrame: the dominant wait has only runtime frames, so there is no user synchronization point to name.
func TestParallelNoUserFrame(t *testing.T) {
	s := parallelSummary(12*time.Second, tracex.Wait{Reason: "sync", Total: 9 * time.Second,
		Stack: []tracex.Frame{{Function: "sync.(*Mutex).Lock", File: "mutex.go", Line: 80}}})
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("no user frame: findings = %v; want none", fs)
	}
}

// TestParallelRuntimeWaitNoDilution: a wait with only runtime frames (the trace's own goroutines) is not part of the blocked time, so it
// does not halve the share of the user mutex. The mutex holds 6 s of the 6 s of program waits: a share of 1.0, above 0.50.
func TestParallelRuntimeWaitNoDilution(t *testing.T) {
	s := parallelSummary(12*time.Second, serialWait("sync", 6*time.Second),
		tracex.Wait{Reason: "sync", Total: 6 * time.Second, Stack: []tracex.Frame{{Function: "runtime.gopark", File: "p.go", Line: 1}}})
	fs := parallelFindings(s, user, program, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("findings = %d; want 1: runtime-only waits must not dilute the share", len(fs))
	}
	if e, ok := findEvidence(fs[0], "wait_share"); !ok || e.Value != 1 {
		t.Errorf("wait_share = %+v; want 1", e)
	}
}

// TestParallelSleepNotSyncPoint: a sleep of 9 s in user code is not a synchronization point, so it is not the site. The only
// synchronization point is a 1 s mutex, a share of 0.10 of the 10 s blocked, which does not fire.
func TestParallelSleepNotSyncPoint(t *testing.T) {
	s := parallelSummary(12*time.Second, serialWait("sleep", 9*time.Second), serialWait("sync", time.Second))
	if fs := parallelFindings(s, user, program, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("sleep dominant: findings = %+v; want none", fs)
	}
}

// TestParallelThresholdExact: a use of exactly 0.30 does not fire (24 s over 80 processor-seconds), and a wait share of exactly 0.50
// does not fire either (5 s of 10 s).
func TestParallelThresholdExact(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := parallelFindings(parallelSummary(24*time.Second, serialWait("sync", 9*time.Second)), user, program, th); len(fs) != 0 {
		t.Errorf("use 0.30: findings = %d; want none", len(fs))
	}
	half := parallelSummary(12*time.Second, serialWait("sync", 5*time.Second),
		tracex.Wait{Reason: "sleep", Total: 5 * time.Second, Stack: []tracex.Frame{{Function: "time.Sleep", File: "t.go", Line: 1}}})
	if fs := parallelFindings(half, user, program, th); len(fs) != 0 {
		t.Errorf("wait share 0.50: findings = %d; want none", len(fs))
	}
}

// TestParallelEdges: a summary without duration or processors, without waits, and with two user synchronization points keeps the one
// with the larger share; a trace the rule cannot read gives no finding through Detect.
func TestParallelEdges(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := parallelFindings(&tracex.Summary{Procs: 8}, user, program, th); len(fs) != 0 {
		t.Errorf("no duration: findings = %v; want none", fs)
	}
	if fs := parallelFindings(&tracex.Summary{Duration: time.Second}, user, program, th); len(fs) != 0 {
		t.Errorf("no processors: findings = %v; want none", fs)
	}
	if fs := parallelFindings(parallelSummary(time.Second), user, program, th); len(fs) != 0 {
		t.Errorf("no waits: findings = %v; want none", fs)
	}
	two := parallelSummary(12*time.Second, serialWait("sync", 6*time.Second),
		tracex.Wait{Reason: "chan receive", Total: 2 * time.Second, Stack: []tracex.Frame{{Function: "example.com/app/c.H", File: "c.go", Line: 5}}})
	two.TopWaits[1].Stack = append(two.TopWaits[1].Stack, tracex.Frame{Function: "example.com/app/c.H", File: "c.go", Line: 5})
	fs := parallelFindings(two, user, program, th)
	if len(fs) != 1 || fs[0].Location.Function != "example.com/app/serial.work" {
		t.Fatalf("two waits: %+v; want serial.work, the larger share", fs)
	}
	if fs, err := (lowParallelism{}).Detect(context.Background(), emptyBundle(t), th); fs != nil || err != nil {
		t.Errorf("Detect without trace = %v, %v; want nil, nil", fs, err)
	}
}
