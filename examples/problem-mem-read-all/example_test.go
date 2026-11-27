// File example_test.go holds the invariants of problem-mem-read-all (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives mem.read_all in defect, in this file.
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
	if !exampletest.HasFinding(got, "mem.read_all", "defect", "main.go") {
		t.Fatalf("mem.read_all in defect not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no mem.read_all in this file (PRJ-08 §3).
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
	if exampletest.FindingsIn(got, "mem.read_all", "main.go") != 0 {
		t.Fatalf("mem.read_all in main.go with -fixed: %+v", got.Findings)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
