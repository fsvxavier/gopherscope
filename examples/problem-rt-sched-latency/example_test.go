// File example_test.go holds the invariants of problem-rt-sched-latency (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives rt.sched_latency in churn, the function of the load, in this file. It logs every finding,
// so a run shows where each one points.
func TestProblemFound(t *testing.T) {
	r, err := scenario(false, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	for _, f := range got.Findings {
		t.Logf("finding %s %s", f.Code, exampletest.Where(f))
	}
	if !exampletest.HasFinding(got, "rt.sched_latency", "churn", "main.go") {
		t.Fatalf("rt.sched_latency in churn not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no rt.sched_latency in this file, and no finding of high or critical severity
// (RFC-0016 §9 T3, RFC-0016 §10.1 2026-11-27 item 3).
func TestFixedClean(t *testing.T) {
	procs, gc, gs := runtimeState()
	r, err := scenario(true, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	assertRestored(t, procs, gc, gs)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	for _, f := range got.Findings {
		t.Logf("finding with -fixed %s %s", f.Code, exampletest.Where(f))
	}
	if n := exampletest.CountCode(got, "rt.sched_latency"); n != 0 {
		t.Fatalf("rt.sched_latency with -fixed, in %d findings: %+v", n, got.Findings)
	}
	for _, n := range got.NotEvaluated {
		if n.Code == "rt.sched_latency" {
			t.Fatalf("rt.sched_latency not evaluated with -fixed: %s", n.Reason)
		}
	}
	for _, f := range got.Findings {
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding with -fixed: %s", f.Code)
		}
	}
}

// runtimeState returns GOMAXPROCS, the GC percent and the goroutine count, so a test can prove that a scenario puts them back.
func runtimeState() (procs, gc, goroutines int) {
	gc = debug.SetGCPercent(100)
	debug.SetGCPercent(gc)
	return runtime.GOMAXPROCS(0), gc, runtime.NumGoroutine()
}

// assertRestored fails when the scenario left GOMAXPROCS or the GC percent changed, or left goroutines behind (RFC-0016 §5 R4). The goroutine
// count is polled for a short time, because the session may still be closing its own.
func assertRestored(t *testing.T, procs, gc, goroutines int) {
	t.Helper()
	p, g, n := runtimeState()
	for deadline := time.Now().Add(2 * time.Second); n > goroutines && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		n = runtime.NumGoroutine()
	}
	if p != procs || g != gc || n > goroutines {
		t.Fatalf("scenario left the runtime changed: GOMAXPROCS %d -> %d, GC percent %d -> %d, goroutines %d -> %d", procs, p, gc, g, goroutines, n)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
