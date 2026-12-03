// File recorded_test.go runs conc.goroutine_leak on the recorded goroutine pairs of the sample programs (PRJ-08 §3, second layer): the
// real symbol names of each Go version the module supports must give the same finding on the marked line (PRJ-12 §2 V9).

package conc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/internal/testprog/workerpool"
	"github.com/fsvxavier/gopherscope/report"
)

// Source files of the samples, relative to the module root, which hold the markers (PRJ-08 §3).
const (
	goleakChanSrc = "internal/testprog/goleakchan/main.go"
	goleakHTTPSrc = "internal/testprog/goleakhttp/main.go"
	workerPoolSrc = "internal/testprog/workerpool/main.go"
	deadlockSrc   = "internal/testprog/deadlockab/main.go"
)

// onlyExpect reads the markers of src and returns the single conc.goroutine_leak marker, failing the test on any other set.
func onlyExpect(t *testing.T, src string) testprog.Expect {
	t.Helper()
	return onlyExpectOf(t, src, "conc.goroutine_leak")
}

// onlyExpectOf reads the markers of src and returns the single marker of code, failing the test on any other set.
func onlyExpectOf(t *testing.T, src, code string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(src)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", src, err)
	}
	if len(exps) != 1 || exps[0].Code != code {
		t.Fatalf("%s: quer um marcador %s, veio %+v", src, code, exps)
	}
	return exps[0]
}

// bundleOf loads inputs as a process that has run for an hour, with the main module of the samples, so no warm-up applies.
func bundleOf(t *testing.T, in []analysis.Input) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// runOn runs conc.goroutine_leak on b with the thresholds of the live tests and returns its findings.
func runOn(t *testing.T, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, _, err := detector.Run(context.Background(), []detector.Detector{leak}, b, liveThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// poolWorkers counts the goroutines of d whose stack has the worker closure of the workerpool sample (the function run.func1 of its
// package). It is how a test shows that the pool is in the dump.
func poolWorkers(d *analysis.GoroutineDump) int {
	n := 0
	for _, g := range d.Goroutines {
		for _, f := range g.Stack {
			if strings.Contains(f.Function, "workerpool.run.func1") {
				n++
				break
			}
		}
	}
	return n
}

// readDump returns the recorded goroutine dump of prog for kind (for example "goroutine.first") and ver, from testdata.
func readDump(t *testing.T, prog, kind, ver string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("%s.%s.%s.dump.txt", prog, kind, ver)))
	if err != nil {
		t.Fatalf("read recorded dump: %v (rode make record)", err)
	}
	return data
}

// recordedRun loads the recorded goroutine pair of prog for ver, and on a Go build that has it, the recorded goroutineleak profile,
// then runs the rule on them and returns its findings. The pair is taken PairGap apart inside a window of 2 s, as liveCapture takes it.
func recordedRun(t *testing.T, prog, ver string) []report.Finding {
	t.Helper()
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	at := t0.Add(liveCapture.Window - liveCapture.PairGap)
	first := testprog.LoadRecorded(t, prog, report.Kind("goroutine.first"), ver)
	second := testprog.LoadRecorded(t, prog, report.KindGoroutine, ver)
	first.Kind, first.TakenAt = report.KindGoroutine, t0
	second.Kind, second.TakenAt = report.KindGoroutine, at
	in := []analysis.Input{first, second}
	if ver == "go1.27" {
		leak := testprog.LoadRecorded(t, prog, report.KindGoroutineLeak, ver)
		leak.Kind, leak.TakenAt = report.KindGoroutineLeak, at
		in = append(in, leak)
	}
	return runOn(t, bundleOf(t, in))
}

// liveCapture is the receita goroutine-growth (PRJ-04 §4): the goroutine pair and, when the runtime has it, the goroutineleak profile.
// The window is 2 s, the longest that Collect allows, and the second portrait is taken at its end, 1.5 s after the first.
var liveCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindGoroutine, report.KindGoroutineLeak},
	Window:  2 * time.Second,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// liveThresholds lowers the growth and the count limits to 20 goroutines, so that a sample which parks 20 goroutines in one second is
// seen. The other limits keep their defaults.
func liveThresholds() detector.Thresholds {
	th := detector.DefaultThresholds()
	th["conc.leak_min_growth"] = 20
	th["conc.leak_min_count"] = 20
	return th
}

// inFile returns the findings of fs whose place is in the sample file src. A sample can leave goroutines blocked after its window (the
// defective channel and the defective request never end), so the later runs of the same test binary see them: the checks read only
// the findings of their own sample.
func inFile(fs []report.Finding, src string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.HasSuffix(f.Location.File, src) {
			out = append(out, f)
		}
	}
	return out
}

// recordedVersions are the Go versions whose recorded pairs are kept: one file per version (make record, ADR-0012 §4).
var recordedVersions = []string{"go1.26", "go1.27"}

// confidenceRecorded is the confidence the recorded version must give: high where the runtime profile was recorded (go1.27), medium
// where only the growth runs (go1.26).
func confidenceRecorded(ver string) report.Confidence {
	if ver == "go1.27" {
		return report.ConfidenceHigh
	}
	return report.ConfidenceMedium
}

// TestRecordedGoLeakChan loads the recorded pairs of goleak-chan for each version: the finding is on the marked send line.
func TestRecordedGoLeakChan(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			testprog.AssertFinding(t, recordedRun(t, "goleak-chan", ver), onlyExpect(t, goleakChanSrc), testprog.WithConfidence(confidenceRecorded(ver)))
		})
	}
}

// TestRecordedGoLeakHTTP loads the recorded pairs of goleak-http for each version: the finding is on the marked call line, with medium
// confidence on both, since the runtime profile does not see I/O.
func TestRecordedGoLeakHTTP(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			testprog.AssertFinding(t, recordedRun(t, "goleak-http", ver), onlyExpect(t, goleakHTTPSrc), testprog.WithConfidence(report.ConfidenceMedium))
		})
	}
}

// TestRecordedWorkerPool loads the recorded pair of workerpool for each version. The dump of the first portrait, taken while the pool
// is idle, holds the whole pool (RFC-0006 §9 T3); no conc.goroutine_leak of the pool's file is above low.
func TestRecordedWorkerPool(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
			first := testprog.LoadRecorded(t, "workerpool", report.Kind("goroutine.first"), ver)
			second := testprog.LoadRecorded(t, "workerpool", report.KindGoroutine, ver)
			first.Kind, first.TakenAt, first.Text = report.KindGoroutine, t0, readDump(t, "workerpool", "goroutine.first", ver)
			second.Kind, second.TakenAt = report.KindGoroutine, t0.Add(liveCapture.Window-liveCapture.PairGap)
			b := bundleOf(t, []analysis.Input{first, second})
			d, ok := b.Dump()
			if !ok {
				t.Fatal("the bundle has no goroutine dump")
			}
			if n := poolWorkers(d); n < workerpool.Workers {
				t.Errorf("%s: the dump holds %d workers of the pool, want at least %d", ver, n, workerpool.Workers)
			}
			for _, f := range inFile(runOn(t, b), workerPoolSrc) {
				if f.Confidence != report.ConfidenceLow {
					t.Errorf("%s: %s confidence %s at %s:%d; want low at most", ver, f.Code, f.Confidence, f.Location.Function, f.Location.Line)
				}
			}
		})
	}
}

// TestRecordedDeadlock is T4 of RFC-0006 §9 on the recorded dump: the dump of deadlock-ab taken after 70 s of wait (make record) gives
// conc.deadlock on the marked line with the default limit of 1 minute, on each Go version.
func TestRecordedDeadlock(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			in := testprog.LoadRecorded(t, "deadlock-ab", report.KindGoroutine, ver)
			in.Text, in.TakenAt = readDump(t, "deadlock-ab", "goroutine", ver), t0
			fs, err := stuck.Detect(context.Background(), bundleOf(t, []analysis.Input{in}), detector.DefaultThresholds())
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			testprog.AssertFinding(t, fs, onlyExpectOf(t, deadlockSrc, "conc.deadlock"), testprog.WithConfidence(report.ConfidenceMedium))
		})
	}
}
