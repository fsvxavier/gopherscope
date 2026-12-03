// File example_test.go holds the invariants of problem-io-n-plus-one (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives io.n_plus_one in listOrders, in this file. The rule is of confidence low (RFC-0007 §5 R3):
// it shows the concentration of the samples in the caller, and the README says so.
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
	if !exampletest.HasFinding(got, "io.n_plus_one", "listOrders", "main.go") {
		t.Fatalf("io.n_plus_one in listOrders not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no io.n_plus_one in this file, and no finding of high or critical severity
// (RFC-0016 §9 T3, §10.1 2026-11-27 item 3).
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
	if exampletest.FindingsIn(got, "io.n_plus_one", "main.go") != 0 {
		t.Fatalf("io.n_plus_one in main.go with -fixed: %+v", got.Findings)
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
