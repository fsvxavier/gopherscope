// File example_test.go holds the invariants of problem-conc-mutex-contention (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives conc.mutex_contention in critical, in this file.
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
	if !exampletest.HasFinding(got, "conc.mutex_contention", "critical", "main.go") {
		t.Fatalf("conc.mutex_contention in critical not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no conc.mutex_contention in this file, and no finding of high or critical
// severity (RFC-0016 §9 T3, §10.1 2026-11-27 item 3).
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
	if exampletest.FindingsIn(got, "conc.mutex_contention", "main.go") != 0 {
		t.Fatalf("conc.mutex_contention in main.go with -fixed: %+v", got.Findings)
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
