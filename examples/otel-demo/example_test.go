// File example_test.go holds the tests of the commands of README.md of the otel-demo example (RFC-0016 §5 R6, §9 T4) and of the path of
// -record. The invariants of the demonstration are in demo_test.go.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}

// TestRecordReport runs the path of -record: the session recordSession alone, whose report has cpu.busy_loop, written by
// exampletest.Record as report.json and report.html (RFC-0017 §10.1, 2026-12-01). The flow of main with -otlp is not run here, because it
// needs a collector listening.
func TestRecordReport(t *testing.T) {
	r, err := recordReport("en-US")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range r.Findings {
		found = found || f.Code == "cpu.busy_loop"
	}
	if !found {
		t.Errorf("the report of %s has no cpu.busy_loop", recordSession)
	}
	dir := t.TempDir()
	if err := exampletest.Record(dir, r); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report.json", "report.html"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}
