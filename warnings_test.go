// File warnings_test.go checks the note that the report carries when the goroutine leak profile is empty (ADR-0008 §7): a block
// on I/O does not show in the runtime profile, so an empty leak profile is not proof of no leak.

package gopherscope

import (
	"context"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// TestRuntimeEmptyNote proves that an empty goroutineleak profile adds the note to Warnings, and that a profile with samples does not.
func TestRuntimeEmptyNote(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	empty := analysistest.Profile("leak", report.KindGoroutineLeak, "goroutine", "count")
	r, err := s.Analyze(context.Background(), []analysis.Input{empty})
	if err != nil {
		t.Fatal(err)
	}
	if !hasNote(r.Warnings) {
		t.Fatalf("empty goroutineleak: warnings = %q, want the ADR-0008 note", r.Warnings)
	}

	full := analysistest.Profile("leak", report.KindGoroutineLeak, "goroutine", "count",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.wait", File: "app.go", Line: 3}}, Value: 1})
	r, err = s.Analyze(context.Background(), []analysis.Input{full})
	if err != nil {
		t.Fatal(err)
	}
	if hasNote(r.Warnings) {
		t.Fatalf("goroutineleak with samples: note present: %q", r.Warnings)
	}
}

func hasNote(ws []string) bool {
	for _, w := range ws {
		if strings.Contains(w, "goroutineleak") {
			return true
		}
	}
	return false
}
