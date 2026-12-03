// File example_test.go holds the invariants of problem-conc-thread-creation (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).
//
// The check of the defect is by code and not by location: the threadcreate profile has no user stack, so the finding is process-wide
// (RFC-0016 §10.1 2026-11-27 item 1, the precedent of cpu.gc_pressure in RFC-0004 §10.1).

package main

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// settle waits until the goroutines of a scenario have ended, so that the count is the one before it (RFC-0016 §5 R4).
func settle(t *testing.T, base int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > base {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines left after the scenario: %d, before it %d", runtime.NumGoroutine(), base)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestFixedClean runs first, on purpose: the defect leaves its system threads created, and the threadcreate count of the library is the
// total since the process started, so a defective run before this one would count its threads here (RFC-0006 §5 R6).
func TestFixedClean(t *testing.T) {
	base := runtime.NumGoroutine()
	r, err := scenario(true, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if exampletest.CountCode(got, "conc.thread_creation") != 0 {
		t.Fatalf("conc.thread_creation with -fixed: %+v", got.Findings)
	}
	for _, f := range got.Findings {
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding with -fixed: %s", f.Code)
		}
	}
	settle(t, base)
}

// TestProblemFound proves that the defect gives conc.thread_creation, by code (see the comment on the file).
func TestProblemFound(t *testing.T) {
	base := runtime.NumGoroutine()
	r, err := scenario(false, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if exampletest.CountCode(got, "conc.thread_creation") == 0 {
		t.Fatalf("conc.thread_creation not found; findings = %d", len(got.Findings))
	}
	settle(t, base)
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
