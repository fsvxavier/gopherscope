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

// recordedAlloc loads the recorded CPU profile and heap pair of prog for goVersion and returns the bundle of the allocation rules, with the
// same window as the live run (samples_test.go allocCapture).
func recordedAlloc(t *testing.T, prog, goVersion string) *analysis.Bundle {
	t.Helper()
	first := testprog.LoadRecorded(t, prog, report.Kind("heap.first"), goVersion)
	second := testprog.LoadRecorded(t, prog, report.KindHeap, goVersion)
	cpu := testprog.LoadRecorded(t, prog, report.KindCPU, goVersion)
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first.Kind, first.TakenAt = report.KindHeap, t0
	second.Kind, second.TakenAt = report.KindHeap, t0.Add(allocCapture.Window-allocCapture.PairGap)
	cpu.TakenAt, cpu.Duration = t0, allocCapture.Window
	b, err := analysis.Load([]analysis.Input{first, second, cpu}, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// recordedRules are the four allocation rules of R2 to R5, in the order of R6.
var recordedRules = []detector.Detector{concat, readall, escape, churn}

// TestRecordedAllocations runs the four allocation rules on the recorded samples of each Go version: the defective sample gives its
// finding on the marked line, with its subtype where the CPU profile gives one (PRJ-08 §3, second layer).
func TestRecordedAllocations(t *testing.T) {
	cases := []struct {
		prog, src, subtype string
	}{
		{"churn", churnSrc, "growslice"},
		{"bytesconv", bytesConvSrc, "bytes_string_conv"},
		{"readall", readAllSrc, ""},
		{"concat", concatSrc, ""},
		{"escape", escapeSrc, ""},
	}
	for _, ver := range recordedVersions {
		for _, c := range cases {
			t.Run(ver+"/"+c.prog, func(t *testing.T) {
				fs, _, err := detector.Run(context.Background(), recordedRules, recordedAlloc(t, c.prog, ver), allocThresholds())
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				e := expectOf(t, c.src, codeOfSample(c.prog))
				testprog.AssertFinding(t, fs, e)
				if c.subtype != "" {
					if sub, _ := subtypeAt(fs, e.Code, e.Line); sub != c.subtype {
						t.Errorf("subtipo = %q, quer %q", sub, c.subtype)
					}
				}
			})
		}
	}
}

// codeOfSample returns the problem code that the sample prog plants.
func codeOfSample(prog string) string {
	switch prog {
	case "churn", "bytesconv":
		return "mem.alloc_churn"
	case "readall":
		return "mem.read_all"
	case "concat":
		return "mem.string_concat"
	default:
		return "mem.heap_escape"
	}
}
