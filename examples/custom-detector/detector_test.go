// File detector_test.go checks the detector of the user on synthetic profiles (BE-F4-002, RFC-0003 §4.1): it fires above the threshold,
// does not fire below it, and the comparison at the exact threshold is strict.

package main

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// cpuWith returns a synthetic cpu profile whose only function is handler, with flat time value nanoseconds.
func cpuWith(value int64) analysis.Input {
	return analysistest.CPU("cpu", analysistest.Sample{
		Stack: []analysistest.Frame{{Function: "main.handler", File: "main.go", Line: 9}}, Value: value,
	})
}

// run analyzes the synthetic profile with the detector of the user and returns the findings of acme.big_response.
func run(t *testing.T, value int64) []report.Finding {
	t.Helper()
	s, err := gopherscope.New(gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{cpuWith(value)})
	if err != nil {
		t.Fatal(err)
	}
	var out []report.Finding
	for _, f := range r.Findings {
		if f.Code == "acme.big_response" {
			out = append(out, f)
		}
	}
	return out
}

// TestFiresAboveThreshold: 2 ms of flat time is above the default of 1 ms, so the rule reports the function with its evidence.
func TestFiresAboveThreshold(t *testing.T) {
	fs := run(t, 2e6)
	if len(fs) != 1 || fs[0].Location.Function != "main.handler" || len(fs[0].Evidence) != 1 {
		t.Fatalf("findings = %+v, want one finding in main.handler", fs)
	}
	if fs[0].Title == "" || fs[0].Runbook != "" {
		t.Fatalf("the finding must keep its own title and have no runbook: %+v", fs[0])
	}
}

// TestSilentBelowThreshold: 0.5 ms is below the default, and the rule stays quiet.
func TestSilentBelowThreshold(t *testing.T) {
	if fs := run(t, 5e5); len(fs) != 0 {
		t.Fatalf("findings = %d below the threshold, want 0", len(fs))
	}
}

// TestExactThresholdIsSilent: the comparison is strict, so a value of exactly acme.max_body (1 ms) is not reported.
func TestExactThresholdIsSilent(t *testing.T) {
	if fs := run(t, 1e6); len(fs) != 0 {
		t.Fatalf("findings = %d at the exact threshold, want 0", len(fs))
	}
}
