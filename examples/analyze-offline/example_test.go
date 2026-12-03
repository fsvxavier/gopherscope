// File example_test.go holds the invariants of analyze-offline (RFC-0016 §5 R4, §9 T3): the committed profile gives the planted
// cpu.hot_path, and the report is valid. It runs the commands of its README (R6).

package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestOfflineFindsHotLoop analyzes the committed profile and checks that cpu.hot_path is on Hot, in this file.
func TestOfflineFindsHotLoop(t *testing.T) {
	r, err := analyzeFile("input")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "cpu.hot_path", "Hot", "main.go") {
		t.Fatalf("cpu.hot_path in Hot not found; findings = %d", len(got.Findings))
	}
}

// TestEmptyInputIsAnError proves that Analyze refuses an empty set of profiles (RFC-0001 §4.1), so the example cannot print an empty
// report by mistake.
func TestEmptyInputIsAnError(t *testing.T) {
	s, err := gopherscope.New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Analyze(context.Background(), []analysis.Input{}); err == nil {
		t.Fatal("Analyze accepted no profile")
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
