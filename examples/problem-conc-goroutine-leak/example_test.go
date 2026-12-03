// File example_test.go holds the invariants of problem-conc-goroutine-leak (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// settle waits until the goroutines of a scenario have ended, so that the count is the one before it. The scenario releases the
// goroutines of the defect once its window is over; this waits for them to leave (RFC-0016 §5 R4).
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

// TestProblemFound proves that the defect gives conc.goroutine_leak in send, in this file, and that the goroutines are released after.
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
	if !exampletest.HasFinding(got, "conc.goroutine_leak", "send", "main.go") {
		t.Fatalf("conc.goroutine_leak in send not found; findings = %d", len(got.Findings))
	}
	settle(t, base)
}

// TestFixedClean proves that the corrected version gives no conc.goroutine_leak in this file, and no finding of high or critical
// severity (RFC-0016 §9 T3, RFC-0016 §10.1 2026-11-27 item 3).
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
	if exampletest.FindingsIn(got, "conc.goroutine_leak", "main.go") != 0 {
		t.Fatalf("conc.goroutine_leak in main.go with -fixed: %+v", got.Findings)
	}
	for _, f := range got.Findings {
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding with -fixed: %s", f.Code)
		}
	}
	settle(t, base)
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
