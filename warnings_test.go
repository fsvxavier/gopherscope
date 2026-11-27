// File warnings_test.go checks the note that the report carries when the goroutine leak profile is empty (ADR-0008 §7): a block
// on I/O does not show in the runtime profile, so an empty leak profile is not proof of no leak. The note comes from the catalog
// in both languages (RFC-0015 §10.1).

package gopherscope

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// TestRuntimeEmptyNote proves that an empty goroutineleak profile adds the catalog note in the language of the Scope, and that a
// profile with samples adds nothing.
func TestRuntimeEmptyNote(t *testing.T) {
	for _, lang := range []string{"pt-BR", "en-US"} {
		t.Run(lang, func(t *testing.T) {
			s, err := New(WithLang(lang))
			if err != nil {
				t.Fatal(err)
			}
			want, err := report.Message(lang, "goroutineleak_empty")
			if err != nil || want == "" {
				t.Fatalf("catalog has no goroutineleak_empty in %s: %v", lang, err)
			}
			empty := analysistest.Profile("leak", report.KindGoroutineLeak, "goroutine", "count")
			r, err := s.Analyze(context.Background(), []analysis.Input{empty})
			if err != nil {
				t.Fatal(err)
			}
			if !contains(r.Warnings, want) {
				t.Fatalf("empty goroutineleak: warnings = %q, want %q", r.Warnings, want)
			}
		})
	}
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	full := analysistest.Profile("leak", report.KindGoroutineLeak, "goroutine", "count",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.wait", File: "app.go", Line: 3}}, Value: 1})
	r, err := s.Analyze(context.Background(), []analysis.Input{full})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Fatalf("goroutineleak with samples: warnings = %q", r.Warnings)
	}
}

func contains(ws []string, want string) bool {
	for _, w := range ws {
		if w == want {
			return true
		}
	}
	return false
}
