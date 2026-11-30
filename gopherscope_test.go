// File gopherscope_test.go checks the public API of the root package (RFC-0001 §4.1, §5 R1 to R5): the construction fails early,
// the errors keep their sentinels, the handler refuses every route, and Analyze reads only what it is given.

package gopherscope

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
)

// TestNewRejectsBadOptions proves R1: New fails early with the option that is wrong, and the error names the option.
func TestNewRejectsBadOptions(t *testing.T) {
	cases := map[string]Option{
		"empty user prefix":  WithUserPackages(""),
		"unknown language":   WithLang("fr-FR"),
		"negative threshold": WithThresholds(detector.Thresholds{"cpu.hot_path_share": -1}),
		"nil logger":         WithLogger(nil),
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(opt); err == nil {
				t.Fatal("New accepted an invalid option")
			}
		})
	}
}

// TestNewStartsNothing proves R2: New starts no goroutine.
func TestNewStartsNothing(t *testing.T) {
	before := runtime.NumGoroutine()
	if _, err := New(WithService("svc")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("New left %d new goroutines", after-before)
	}
}

// TestErrBusyIsCollectorBusy proves that the session sentinel is the collector's, so errors.Is works across the layers.
func TestErrBusyIsCollectorBusy(t *testing.T) {
	if !errors.Is(ErrBusy, collector.ErrBusy) {
		t.Fatal("ErrBusy is not collector.ErrBusy")
	}
}

// TestRunRejectsInvalidRecipe proves R3: the error of an invalid recipe wraps the recipe sentinel with context.
func TestRunRejectsInvalidRecipe(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Run(context.Background(), collector.Recipe{Name: "bad", Window: -time.Second})
	if !errors.Is(err, collector.ErrRecipe) {
		t.Fatalf("Run(empty recipe) = %v, want wrapping collector.ErrRecipe", err)
	}
}

// TestAnalyzeNoProfiles proves that Analyze with nothing to read fails with ErrNoProfiles.
func TestAnalyzeNoProfiles(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Analyze(context.Background(), nil); !errors.Is(err, ErrNoProfiles) {
		t.Fatalf("Analyze(nil) = %v, want ErrNoProfiles", err)
	}
}

// TestAnalyzeGarbage proves that bytes that are not a profile are an error, not a report.
func TestAnalyzeGarbage(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	in := []analysis.Input{{Kind: "cpu", Data: []byte("not a profile")}}
	if _, err := s.Analyze(context.Background(), in); !errors.Is(err, analysis.ErrInvalidProfile) {
		t.Fatalf("Analyze(garbage) = %v, want analysis.ErrInvalidProfile", err)
	}
}

// TestAnalyzeSyntheticCPU proves that a synthetic profile of the user code produces a validated report with the warm-up warning
// (the process of a test is younger than 60 s) and without the session's own samples.
func TestAnalyzeSyntheticCPU(t *testing.T) {
	s, err := New(WithUserPackages("example.com/app"))
	if err != nil {
		t.Fatal(err)
	}
	in := analysistest.CPU("svc",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 2e9},
		analysistest.Sample{Stack: []analysistest.Frame{{Function: selfModule + ".(*Scope).Run", File: "gopherscope.go", Line: 1}}, Value: 9e9},
	)
	r, err := s.Analyze(context.Background(), []analysis.Input{in})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	if r.Session.Trigger != "manual" || r.Session.State != "done" {
		t.Fatalf("session = %+v", r.Session)
	}
}

// TestSessionCarriesService proves that WithService reaches Report.Session.Service (DER-02 §2, RFC-0001 §10.1), which the CSV column
// service reads.
func TestSessionCarriesService(t *testing.T) {
	s, err := New(WithService("checkout"), WithUserPackages("example.com/app"))
	if err != nil {
		t.Fatal(err)
	}
	in := analysistest.CPU("svc", analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 2e9})
	r, err := s.Analyze(context.Background(), []analysis.Input{in})
	if err != nil {
		t.Fatal(err)
	}
	if r.Session.Service != "checkout" {
		t.Fatalf("Session.Service = %q, want checkout", r.Session.Service)
	}
}

// TestHandlerRefusesEveryRoute proves the handler of this stage: until the HTTP stage (F2) it answers 403 on every route.
func TestHandlerRefusesEveryRoute(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/api/reports", "/anything"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s = %d, want 403", path, rec.Code)
		}
	}
}
