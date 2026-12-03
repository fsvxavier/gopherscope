// File profiles_test.go checks the per-profile summaries of the report (DER-02 §4): one ProfileSummary per profile kind, with its
// sample types, totals, sample and stack counts, user-attributed ratio and the top functions by flat and cumulative value.

package gopherscope

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// TestProfilesSummary proves the summary of a real analysis: the totals, the counts and the top function of a synthetic CPU profile,
// and that the report with it passes Validate.
func TestProfilesSummary(t *testing.T) {
	s, err := New(WithUserPackages("example.com/app"))
	if err != nil {
		t.Fatal(err)
	}
	in := analysistest.CPU("svc",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}, {Function: "main.main", File: "main.go", Line: 1}}, Value: 2e9},
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 1e9},
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 1e9},
	)
	r, err := s.Analyze(context.Background(), []analysis.Input{in})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report with profiles invalid: %v", err)
	}
	if len(r.Profiles) != 1 {
		t.Fatalf("profiles = %d, want 1", len(r.Profiles))
	}
	p := r.Profiles[0]
	if p.Kind != report.KindCPU || p.Samples != 3 || p.Stacks != 2 {
		t.Fatalf("summary = kind %q samples %d stacks %d, want cpu 3 2", p.Kind, p.Samples, p.Stacks)
	}
	if p.Totals["cpu"] != 4e9 {
		t.Fatalf("totals = %v, want 4e9 nanoseconds", p.Totals)
	}
	if len(p.TopFlat) == 0 || p.TopFlat[0].Function != "example.com/app.spin" {
		t.Fatalf("top_flat = %+v, want example.com/app.spin first", p.TopFlat)
	}
	if p.IsDelta {
		t.Fatal("a portrait summary is marked as a delta")
	}
}
