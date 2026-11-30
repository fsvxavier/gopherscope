// File ioint_benchmark_test.go measures the io rules over a recorded goroutine profile with its dump (pool starvation and slow calls) and
// over a recorded cpu profile (N+1 queries), PRJ-08 §5 and PRJ-09 §2. The bundles are built before the loop.

package ioint

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// BenchmarkDetectIO runs the io rules over two bundles: the goroutine profile and dump of httppool, and the cpu profile of nplus (go1.27).
func BenchmarkDetectIO(b *testing.B) {
	ds := detector.Default()
	th := detector.DefaultThresholds()
	meta := analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour}
	opts := analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"}

	b.Run("goroutine", func(b *testing.B) {
		in := testprog.LoadRecorded(b, "httppool", report.KindGoroutine, "go1.27")
		dump, err := os.ReadFile(filepath.Join("testdata", "httppool.goroutine.go1.27.dump.txt"))
		if err != nil {
			b.Fatal(err)
		}
		in.Text = dump
		bun, err := analysis.Load([]analysis.Input{in}, meta, opts)
		if err != nil {
			b.Fatal(err)
		}
		benchIO(b, ds, th, bun)
	})
	b.Run("cpu", func(b *testing.B) {
		in := testprog.LoadRecorded(b, "nplus", report.KindCPU, "go1.27")
		bun, err := analysis.Load([]analysis.Input{in}, meta, opts)
		if err != nil {
			b.Fatal(err)
		}
		benchIO(b, ds, th, bun)
	})
}

// benchIO runs the rules over bun in a loop, after one run that reports how many findings the bundle gives.
func benchIO(b *testing.B, ds []detector.Detector, th detector.Thresholds, bun *analysis.Bundle) {
	b.Helper()
	fs, _, err := detector.Run(context.Background(), ds, bun, th)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := detector.Run(context.Background(), ds, bun, th); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(fs)), "findings")
}
