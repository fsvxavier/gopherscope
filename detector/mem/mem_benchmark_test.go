// File mem_benchmark_test.go measures the allocation rules over the recorded heap pair and cpu profile of churn (PRJ-08 §5, PRJ-09 §2).
// The bundle is built before the loop; the timing is the rules alone.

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

// BenchmarkDetectMem runs the mem rules over the recorded heap pair and cpu profile of churn (go1.27), taken as allocCapture takes them.
func BenchmarkDetectMem(b *testing.B) {
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := testprog.LoadRecorded(b, "churn", report.Kind("heap.first"), "go1.27")
	second := testprog.LoadRecorded(b, "churn", report.KindHeap, "go1.27")
	cpu := testprog.LoadRecorded(b, "churn", report.KindCPU, "go1.27")
	first.Kind, first.TakenAt = report.KindHeap, t0
	second.Kind, second.TakenAt = report.KindHeap, t0.Add(allocCapture.Window-allocCapture.PairGap)
	cpu.TakenAt, cpu.Duration = t0, allocCapture.Window
	bun, err := analysis.Load([]analysis.Input{first, second, cpu}, analysis.Meta{Uptime: time.Hour},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		b.Fatal(err)
	}
	ds := detector.Default()
	th := detector.DefaultThresholds()
	fs, _, err := detector.Run(context.Background(), ds, bun, th)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(fs)), "findings")
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := detector.Run(context.Background(), ds, bun, th); err != nil {
			b.Fatal(err)
		}
	}
}
