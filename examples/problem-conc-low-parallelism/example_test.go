// File example_test.go holds the invariants of problem-conc-low-parallelism (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives conc.low_parallelism in work, in this file. It logs every finding, so a run shows where each one points.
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
	if !exampletest.HasFinding(got, "conc.low_parallelism", "work", "main.go") {
		t.Fatalf("conc.low_parallelism in work not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no conc.low_parallelism in this file, and no finding of high or critical severity
// (RFC-0016 §9 T3, RFC-0016 §10.1 2026-11-27 item 3).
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
	for _, f := range got.Findings {
		t.Logf("finding with -fixed %s %s", f.Code, exampletest.Where(f))
	}
	if exampletest.FindingsIn(got, "conc.low_parallelism", "main.go") != 0 {
		t.Fatalf("conc.low_parallelism in main.go with -fixed: %+v", got.Findings)
	}
	for _, f := range got.Findings {
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding with -fixed: %s", f.Code)
		}
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
