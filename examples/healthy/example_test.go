// File example_test.go holds the invariants of the healthy example (RFC-0016 §5 R4 c, ADR-0021 item 1) and runs the commands of its README.

package main

import (
	"encoding/json"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestNoFindings proves that the report of the healthy service is valid and has no finding: a finding here would be a false positive.
func TestNoFindings(t *testing.T) {
	r, err := scenario("en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if len(got.Findings) != 0 {
		t.Fatalf("healthy service with %d findings: %+v", len(got.Findings), got.Findings)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
