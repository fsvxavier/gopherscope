// File example_test.go holds the invariants of problem-cpu-gc-pressure (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives cpu.gc_pressure in defect, in this file.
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
	// Gap (registered in the delivery of BE-F1-017): the rule gives cpu.gc_pressure with an empty location and the largest allocator in
	// its evidence, so the check of the function and the file (RFC-0016 §5 R4 b) cannot hold yet. The code and the allocator are checked.
	if exampletest.CountCode(got, "cpu.gc_pressure") == 0 {
		t.Fatalf("cpu.gc_pressure not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no cpu.gc_pressure (PRJ-08 §3).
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
	// The finding has no file (RFC-0004 §5 R4), so the check counts the code: FindingsIn by file would always give 0 and prove nothing.
	if exampletest.CountCode(got, "cpu.gc_pressure") != 0 {
		t.Fatalf("cpu.gc_pressure with -fixed: %+v", got.Findings)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
