// File example_test.go holds the invariants of problem-conc-deadlock (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestFixedClean runs first, on purpose. The defect leaves its goroutines blocked for good, and the goroutine dump of the library reads
// every goroutine of the test binary, so a defective run before this one would show its blocked goroutines here (the live test of
// detector/conc filters the dump by function name; the library's Run does not). The corrected version gives no conc.deadlock in this
// file, and no finding of high or critical severity (RFC-0016 §9 T3, §10.1 2026-11-27 item 3).
func TestFixedClean(t *testing.T) {
	r, err := scenario(true, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	// The test binary has one goroutine of its own, main.main, blocked on a channel for the whole test. The rule counts it as the only
	// stuck goroutine, so a finding of the test harness (_testmain.go) appears here and not in the program, where main.main runs. The
	// check reads the findings of this file (main.go) only; the report of -fixed (output-fixed/) is the program's, and it has none.
	for _, f := range got.Findings {
		if f.Location.File != "main.go" {
			continue
		}
		if f.Code == "conc.deadlock" {
			t.Fatalf("conc.deadlock in main.go with -fixed: %+v", f)
		}
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding in main.go with -fixed: %s", f.Code)
		}
	}
}

// TestProblemFound proves that the defect gives conc.deadlock in wait, in this file. It leaves the defect's goroutines blocked, as the
// defect does, and so it runs after TestFixedClean.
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
	if !exampletest.HasFinding(got, "conc.deadlock", "wait", "main.go") {
		t.Fatalf("conc.deadlock in wait not found; findings = %d", len(got.Findings))
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
