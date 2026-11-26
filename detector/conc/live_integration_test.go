//go:build integration

// File live_integration_test.go runs conc.goroutine_leak on the live sample programs (PRJ-08 §3, third layer): the defective version
// gives a finding on its marked line, the corrected one gives none. Run it with -tags=integration.

package conc

import (
	"context"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakchan"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/workerpool"
	"github.com/fsvxavier/gopherscope/report"
)

// runtimeHasLeak reports whether this Go build gives the goroutineleak profile (Go 1.27, or 1.26 with the experiment): the test chooses
// its expected confidence by it, because the proof of the runtime is the high confidence (ADR-0008 §5).
func runtimeHasLeak() bool { return pprof.Lookup(string(report.KindGoroutineLeak)) != nil }

// runLive collects the sample name (its defective version, or the corrected one when fixed is true) and runs conc.goroutine_leak on it.
func runLive(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	in := testprog.Collect(t, p, fixed, liveCapture)
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	fs, _, err := detector.Run(context.Background(), []detector.Detector{leak}, b, liveThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// confidenceOfSource is the confidence the sample must get on this Go build: high when the runtime proves the leak, medium when only
// the growth between the portraits shows it.
func confidenceOfSource() report.Confidence {
	if runtimeHasLeak() {
		return report.ConfidenceHigh
	}
	return report.ConfidenceMedium
}

// inFunc returns the findings of fs whose function name contains name, such as "goleakchan.fixed" for the corrected closure.
func inFunc(fs []report.Finding, name string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.Contains(f.Location.Function, name) {
			out = append(out, f)
		}
	}
	return out
}

// TestGoLeakChanLive is T1 of RFC-0006 §9: the goroutines that wait to send on a channel with no receiver give the finding on the send
// line, with high confidence on Go 1.27 and medium where only the growth runs. The corrected version gives no finding in its own code:
// the goroutines that the defective run left blocked sit in the defective closure, which the check does not read.
func TestGoLeakChanLive(t *testing.T) {
	fs := runLive(t, "goleak-chan", false)
	testprog.AssertFinding(t, fs, onlyExpect(t, goleakChanSrc), testprog.WithConfidence(confidenceOfSource()))
	testprog.AssertNoFinding(t, inFunc(runLive(t, "goleak-chan", true), "goleakchan.fixed"), "conc.goroutine_leak")
}

// TestGoLeakHTTPLive is T2 of RFC-0006 §9: the goroutines that wait on an HTTP call without a deadline give the finding on the call line
// with medium confidence, because the runtime profile does not see blocking on I/O (ADR-0008 §2). The corrected version gives no finding
// in its own code. The server handler is shared by both versions, so its goroutines are not read by this check.
func TestGoLeakHTTPLive(t *testing.T) {
	fs := runLive(t, "goleak-http", false)
	testprog.AssertFinding(t, fs, onlyExpect(t, goleakHTTPSrc), testprog.WithConfidence(report.ConfidenceMedium))
	testprog.AssertNoFinding(t, inFunc(runLive(t, "goleak-http", true), "goleakhttp.fixed"), "conc.goroutine_leak")
}

// TestWorkerPoolNotAboveLow is T3 of RFC-0006 §9: an idle pool of workers, parked on a receive, never gives the rule above low.
func TestWorkerPoolNotAboveLow(t *testing.T) {
	for _, f := range inFile(runLive(t, "workerpool", false), workerPoolSrc) {
		if f.Code == "conc.goroutine_leak" && f.Confidence != report.ConfidenceLow {
			t.Errorf("workerpool: %s confidence %s at %s:%d; want low at most", f.Code, f.Confidence, f.Location.Function, f.Location.Line)
		}
	}
}
