// File example_test.go holds the invariants of problem-conc-channel-block (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives conc.channel_block in produce, in this file.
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
	if !exampletest.HasFinding(got, "conc.channel_block", "produce", "main.go") {
		t.Fatalf("conc.channel_block in produce not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no conc.channel_block in produce, and no finding of high or critical severity
// in this file (RFC-0016 §9 T3, §10.1 2026-11-27 item 3).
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
	if exampletest.FindingsIn(got, "conc.channel_block", "main.go") != 0 {
		t.Fatalf("conc.channel_block in main.go with -fixed: %+v", got.Findings)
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
