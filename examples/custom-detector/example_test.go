// File example_test.go holds the invariants of the custom detector example (RFC-0016 §5 R4) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestReportInvariants runs the scenario of main and checks that the report is valid and that the planted function is found on its file.
func TestReportInvariants(t *testing.T) {
	r, err := scenario("en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "acme.big_response", "render", "main.go") {
		t.Fatalf("acme.big_response in render not found; findings = %d", len(got.Findings))
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
