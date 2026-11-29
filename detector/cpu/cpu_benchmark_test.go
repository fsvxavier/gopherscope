// File cpu_benchmark_test.go measures the cpu rules over a recorded profile (PRJ-08 §5, PRJ-09 §2). The bundle is built before the loop, so
// the timing is the rules alone; BenchmarkLoadCPU in package analysis measures the load apart.

package cpu

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// detectorsWithPrefix returns the detectors whose code starts with prefix, in their order.
func detectorsWithPrefix(ds []detector.Detector, prefix string) []detector.Detector {
	var out []detector.Detector
	for _, d := range ds {
		if len(d.Code()) >= len(prefix) && d.Code()[:len(prefix)] == prefix {
			out = append(out, d)
		}
	}
	return out
}

// benchDetect runs ds over bun in a loop. It checks once, before the loop, that the rules produce a finding list, and reports that count.
func benchDetect(b *testing.B, ds []detector.Detector, bun *analysis.Bundle) {
	b.Helper()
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

// BenchmarkDetectCPU runs the cpu rules over the recorded cpu profile of gcpressure (go1.27, the two-second window of tools/record).
func BenchmarkDetectCPU(b *testing.B) {
	in := testprog.LoadRecorded(b, "gcpressure", report.KindCPU, "go1.27")
	bun, err := analysis.Load([]analysis.Input{in}, analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour, Window: 2 * time.Second},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		b.Fatal(err)
	}
	benchDetect(b, detectorsWithPrefix(detector.Default(), "cpu."), bun)
}
