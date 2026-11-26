// File recorded_test.go runs mem.leak on the recorded heap pair of the leakmap sample (PRJ-08 §3, second layer): the real symbol names
// of each Go version the module supports must give the same finding on the marked line (PRJ-12 §2 V9).

package mem

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// recordedVersions are the Go versions whose recorded pair is kept: one file per version (make record, ADR-0012 §4).
var recordedVersions = []string{"go1.26", "go1.27"}

// TestRecordedLeak loads the recorded pair of leakmap for each version: the first portrait is <prog>.heap.first.<go>.pprof and the
// second is <prog>.heap.<go>.pprof. The interval between them is the window minus the gap of the capture.
func TestRecordedLeak(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			first := testprog.LoadRecorded(t, "leakmap", report.Kind("heap.first"), ver)
			second := testprog.LoadRecorded(t, "leakmap", report.KindHeap, ver)
			e := onlyExpect(t, leakMapSrc)
			t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
			first.Kind, first.TakenAt = report.KindHeap, t0
			second.Kind, second.TakenAt = report.KindHeap, t0.Add(liveCapture.Window-liveCapture.PairGap)
			b, err := analysis.Load([]analysis.Input{first, second}, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			fs, _, err := detector.Run(context.Background(), []detector.Detector{leak}, b, detector.DefaultThresholds())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			testprog.AssertFinding(t, fs, e)
		})
	}
}
