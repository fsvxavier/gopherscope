// File errors_test.go covers the error paths of the public API through real seams: a session that is already running, a
// detector that fails or panics, a cancelled analysis, and the options that are not valid. Each error keeps its sentinel.

package gopherscope

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// failing is a detector whose Detect returns an error; it is the seam of the not_evaluated path.
type failing struct{}

func (failing) Code() string         { return "cpu.test_failing" }
func (failing) Needs() []report.Kind { return []report.Kind{report.KindCPU} }
func (failing) Detect(context.Context, *analysis.Bundle, detector.Thresholds) ([]report.Finding, error) {
	return nil, errors.New("boom")
}

// panicking is a detector whose Detect panics; the pipeline must turn it into a not_evaluated entry.
type panicking struct{ failing }

func (panicking) Code() string { return "cpu.test_panic" }

func (panicking) Detect(context.Context, *analysis.Bundle, detector.Thresholds) ([]report.Finding, error) {
	panic("kaboom")
}

// cpuInput is a synthetic cpu profile with one sample of user code, the input of the seams below.
func cpuInput() analysis.Input {
	return analysistest.CPU("svc", analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 1}}, Value: 1e9})
}

// TestRunBusy proves that a second Run while a session runs returns ErrBusy, wrapped with context, from the collector's sentinel.
func TestRunBusy(t *testing.T) {
	first, err := New()
	if err != nil {
		t.Fatal(err)
	}
	second, err := New()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := first.Run(context.Background(), collector.Recipe{Name: "long", Window: 400 * time.Millisecond, Kinds: []report.Kind{report.KindCPU}})
		done <- err
	}()
	for !first.coll.Busy() {
		time.Sleep(time.Millisecond)
	}
	_, err = second.Run(context.Background(), collector.Recipe{Name: "other", Kinds: []report.Kind{report.KindGoroutine}})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("second Run = %v, want ErrBusy", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("first Run = %v", err)
	}
}

// TestAnalyzeDetectorFails proves that a detector error and a detector panic do not stop the session: each becomes a not_evaluated
// entry with its reason, and the report still comes.
func TestAnalyzeDetectorFails(t *testing.T) {
	s, err := New(WithDetectors(failing{}, panicking{}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{cpuInput()})
	if err != nil {
		t.Fatalf("Analyze with failing detectors = %v", err)
	}
	reasons := map[string]string{}
	for _, ne := range r.NotEvaluated {
		reasons[ne.Code] = ne.Reason
	}
	if !strings.Contains(reasons["cpu.test_failing"], "boom") {
		t.Fatalf("error detector reason = %q", reasons["cpu.test_failing"])
	}
	if !strings.Contains(reasons["cpu.test_panic"], "kaboom") {
		t.Fatalf("panicking detector reason = %q", reasons["cpu.test_panic"])
	}
}

// TestAnalyzeCanceled proves that a cancelled context stops the analysis, and the error keeps context.Canceled.
func TestAnalyzeCanceled(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Analyze(ctx, []analysis.Input{cpuInput()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Analyze(cancelled) = %v, want context.Canceled", err)
	}
}

// TestOptionsRejectInvalid proves R1 for the options that were not covered by the first test: a nil detector, and a threshold
// name that is not declared.
func TestOptionsRejectInvalid(t *testing.T) {
	if _, err := New(WithDetectors(nil)); err == nil {
		t.Fatal("WithDetectors(nil) accepted a nil detector")
	}
	if _, err := New(WithThresholds(detector.Thresholds{"no.such_threshold": 1})); err == nil {
		t.Fatal("WithThresholds accepted an undeclared threshold")
	}
}
