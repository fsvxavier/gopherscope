//go:build integration

// File integration_test.go runs the public API on the live sample programs (PRJ-08 §3, third layer): a real session of Run and the
// analysis of the profiles of the cobaias. It proves the planted problems come out and that the session's own samples do not (RFC-0003
// §5 R7, T8). Run it with -tags=integration; the windows are short so that the package stays under 20 s under -race.

package gopherscope

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	"github.com/fsvxavier/gopherscope/report"
)

// liveCapture is the capture of the cobaias: the cpu profile over a window of 1 s, which is short and enough for the samples.
var liveCapture = testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}

// liveThresholds lowers the minimum CPU time of cpu.* detectors (cpu.min_cpu_total, ADR-0013) to what a 2 s window gives under -race,
// where the runtime takes few samples; the planted problem keeps its share of the samples, so the rule is still the one tested.
var liveThresholds = detector.Thresholds{"cpu.min_cpu_total": 5e7}

// TestEndToEnd proves that the planted problems of the samples come out of the analysis of the API.
func TestEndToEnd(t *testing.T) {
	s, err := New(WithThresholds(liveThresholds))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := testprog.Get("busyloop")
	if !ok {
		t.Fatal("cobaia busyloop not registered")
	}
	in := testprog.Collect(t, p, false, liveCapture)
	r, err := s.Analyze(context.Background(), in)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	// The expectations are the markers "gopherscope:expect" of the sample, checked on the marked line (PRJ-08 §3).
	exps, err := testprog.Expectations("internal/testprog/busyloop/main.go")
	if err != nil || len(exps) == 0 {
		t.Fatalf("no expectations in busyloop: %v", err)
	}
	for _, e := range exps {
		testprog.AssertFinding(t, r.Findings, e)
	}
}

// TestSelfExcluded proves that the report of a real Run holds no frame of the module outside the cobaias: the session is not in the
// result, while the planted problem of the cobaia that runs beside it still is (R7, T8).
func TestSelfExcluded(t *testing.T) {
	p, ok := testprog.Get("busyloop")
	if !ok {
		t.Fatal("cobaia busyloop not registered")
	}
	// The cobaia is the entry of its goroutine, not a closure of this package: a closure would put a frame of this test in the
	// stacks, and the samples of the cobaia would be taken for the session's own.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)

	s, err := New(WithThresholds(liveThresholds))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Run(context.Background(), collector.Recipe{Name: "self", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	if !hasCode(r.Findings, "cpu.busy_loop") {
		t.Fatalf("the cobaia's problem is missing; codes = %v", codesOf(r.Findings))
	}
	for _, f := range r.Findings {
		if isSession(f.Location.Function) {
			t.Fatalf("session frame in findings: %+v", f.Location)
		}
	}
	for _, pr := range r.Profiles {
		for _, fs := range pr.TopFlat {
			if isSession(fs.Function) {
				t.Fatalf("session frame in top_flat of %s: %s", pr.Kind, fs.Function)
			}
		}
	}
}

// isSession reports whether fn is a function of this module outside the cobaias.
func isSession(fn string) bool {
	const m = "github.com/fsvxavier/gopherscope"
	if strings.HasPrefix(fn, m+"/internal/testprog/") {
		return false
	}
	return strings.HasPrefix(fn, m+".") || strings.HasPrefix(fn, m+"/")
}

func hasCode(fs []report.Finding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func codesOf(fs []report.Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

var _ = analysis.SelfLabel
