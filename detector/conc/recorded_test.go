// File recorded_test.go runs conc.goroutine_leak on the recorded goroutine pairs of the sample programs (PRJ-08 §3, second layer): the
// real symbol names of each Go version the module supports must give the same finding on the marked line (PRJ-12 §2 V9).

package conc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// Source files of the samples, relative to the module root, which hold the markers (PRJ-08 §3).
const (
	goleakChanSrc = "internal/testprog/goleakchan/main.go"
	goleakHTTPSrc = "internal/testprog/goleakhttp/main.go"
	workerPoolSrc = "internal/testprog/workerpool/main.go"
)

// onlyExpect reads the markers of src and returns the single conc.goroutine_leak marker, failing the test on any other set.
func onlyExpect(t *testing.T, src string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(src)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", src, err)
	}
	if len(exps) != 1 || exps[0].Code != "conc.goroutine_leak" {
		t.Fatalf("%s: quer um marcador conc.goroutine_leak, veio %+v", src, exps)
	}
	return exps[0]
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

// TestRecordedWorkerPool loads the recorded pairs of workerpool: no conc.goroutine_leak above low on either version (RFC-0006 §9 T3).
func TestRecordedWorkerPool(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			// The goroutineleak fixture was recorded in the same process after goleak-chan, so it holds that sample's blocked goroutines too:
			// the check reads only the findings of the pool's own file (see inFile).
			for _, f := range inFile(recordedRun(t, "workerpool", ver), workerPoolSrc) {
				if f.Confidence != report.ConfidenceLow {
					t.Errorf("%s: %s confidence %s at %s:%d; want low at most", ver, f.Code, f.Confidence, f.Location.Function, f.Location.Line)
				}
			}
		})
	}
}
