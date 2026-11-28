// File example_test.go holds the invariants of the OpenTelemetry example (RFC-0016 §5 R4): the planted loop is found on its line, and the
// telemetry of the session reaches the exporters. It runs the commands of its README too (R6).

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestReportInvariants runs the scenario and checks that the report is valid, that the planted loop is found on its line, and that the
// session span was exported.
func TestReportInvariants(t *testing.T) {
	var out bytes.Buffer
	r, err := scenario("en-US", &out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "cpu.busy_loop", "spin", "main.go") {
		t.Fatalf("cpu.busy_loop in spin not found; findings = %d", len(got.Findings))
	}
	if !strings.Contains(out.String(), "gopherscope.session") {
		t.Fatal("the session span was not exported")
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
