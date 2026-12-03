// File example_test.go holds the invariants of problem-mem-heap-escape (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestProblemFound proves that the defect gives mem.heap_escape in newItem, in this file.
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
	if !exampletest.HasFinding(got, "mem.heap_escape", "newItem", "main.go") {
		t.Fatalf("mem.heap_escape in newItem not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean proves that the corrected version gives no mem.heap_escape in this file (PRJ-08 §3).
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
	if exampletest.FindingsIn(got, "mem.heap_escape", "main.go") != 0 {
		t.Fatalf("mem.heap_escape in main.go with -fixed: %+v", got.Findings)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
