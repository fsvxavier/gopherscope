//go:build integration

// File live_integration_test.go runs conc.goroutine_leak on the live sample programs (PRJ-08 §3, third layer): the defective version
// gives a finding on its marked line, the corrected one gives none. Run it with -tags=integration.

package conc

import (
	"bytes"
	"context"
	"runtime/pprof"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/deadlockab"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakchan"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp"
	"github.com/fsvxavier/gopherscope/internal/testprog/workerpool"
	"github.com/fsvxavier/gopherscope/report"
)

// runtimeHasLeak reports whether this Go build gives the goroutineleak profile (Go 1.27, or 1.26 with the experiment): the test chooses
// its expected confidence by it, because the proof of the runtime is the high confidence (ADR-0008 §5).
func runtimeHasLeak() bool { return pprof.Lookup(string(report.KindGoroutineLeak)) != nil }

// liveInputs collects the sample name (its defective version, or the corrected one when fixed is true) with liveCapture.
func liveInputs(t *testing.T, name string, fixed bool) []analysis.Input {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	return testprog.Collect(t, p, fixed, liveCapture)
}

// runLive collects the sample name and runs conc.goroutine_leak on it.
func runLive(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	return runOn(t, bundleOf(t, liveInputs(t, name, fixed)))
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

// dumpOnlyFirst keeps the goroutine dump of the earliest goroutine portrait only. The later portrait is taken after the sample has
// stopped, and its dump would hide what the first one shows: Bundle.Dump reads the newest dump.
func dumpOnlyFirst(in []analysis.Input) {
	first := -1
	for i, x := range in {
		if x.Kind == report.KindGoroutine && len(x.Text) > 0 && (first < 0 || x.TakenAt.Before(in[first].TakenAt)) {
			first = i
		}
	}
	for i := range in {
		if in[i].Kind == report.KindGoroutine && i != first {
			in[i].Text = nil
		}
	}
}

// TestWorkerPoolNotAboveLow is T3 of RFC-0006 §9: an idle pool of workers, parked on a receive, never gives the rule above low. The
// check first proves that the pool is seen: the dump of the first portrait, taken while the pool is idle, holds its workers. The second
// portrait is taken after the pool has stopped, so the bundle's newest dump is the first portrait's.
func TestWorkerPoolNotAboveLow(t *testing.T) {
	in := liveInputs(t, "workerpool", false)
	dumpOnlyFirst(in)
	b := bundleOf(t, in)
	d, ok := b.Dump()
	if !ok {
		t.Fatal("the bundle has no goroutine dump")
	}
	if n := poolWorkers(d); n < workerpool.Workers {
		t.Errorf("the dump holds %d workers of the pool, want at least %d", n, workerpool.Workers)
	}
	for _, f := range inFile(runOn(t, b), workerPoolSrc) {
		if f.Code == "conc.goroutine_leak" && f.Confidence != report.ConfidenceLow {
			t.Errorf("workerpool: %s confidence %s at %s:%d; want low at most", f.Code, f.Confidence, f.Location.Function, f.Location.Line)
		}
	}
}

// sampleOnly keeps, in the goroutine dump of in, only the goroutines whose stack names fn, such as "deadlockab.run" for the defective
// version. A sample leaves its goroutines blocked after its window, in the same test binary, so the later runs would see them and their
// group would be the finding's (the same shortcut as inFile).
func sampleOnly(in []analysis.Input, fn string) {
	for i := range in {
		if in[i].Kind != report.KindGoroutine || len(in[i].Text) == 0 {
			continue
		}
		var keep [][]byte
		for _, blk := range bytes.Split(in[i].Text, []byte("\n\n")) {
			if bytes.Contains(blk, []byte(fn)) {
				keep = append(keep, blk)
			}
		}
		if len(keep) == 0 {
			// shortcut: a dump must still exist, or the rule is not evaluable; this line parses to no goroutine, and the parser counts it as unparsed.
			keep = [][]byte{[]byte("# no goroutine of " + fn)}
		}
		in[i].Text = bytes.Join(keep, []byte("\n\n"))
	}
}

// deadlockDetect runs conc.deadlock on the dump of the deadlock-ab sample, the defective version or the corrected one, with the
// stuck_min_minutes of 0: a window of 2 s cannot show a minute of wait, so this test checks the shape of the problem and the minutes
// are proved by the synthetic cases and by TestRecordedDeadlock (RFC-0006 §9 T4, the lacuna of BE-F1-012).
func deadlockDetect(t *testing.T, fixed bool) []report.Finding {
	t.Helper()
	fn := "deadlockab.run"
	if fixed {
		fn = "deadlockab.fixed"
	}
	in := liveInputs(t, "deadlock-ab", fixed)
	sampleOnly(in, fn)
	th := liveThresholds()
	th["conc.stuck_min_minutes"] = 0
	fs, err := stuck.Detect(context.Background(), bundleOf(t, in), th)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// TestDeadlockABLive is T4 of RFC-0006 §9 on the live sample: the defective version gives conc.deadlock on the marked line, the goroutines
// that wait for the first mutex of the pair, and the corrected version gives none.
func TestDeadlockABLive(t *testing.T) {
	testprog.AssertFinding(t, deadlockDetect(t, false), onlyExpectOf(t, deadlockSrc, "conc.deadlock"), testprog.WithConfidence(report.ConfidenceMedium))
	testprog.AssertNoFinding(t, deadlockDetect(t, true), "conc.deadlock")
}
