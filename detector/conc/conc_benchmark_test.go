// File conc_benchmark_test.go measures the concurrency rules over a recorded goroutine profile, its dump and goroutineleak profile
// (PRJ-08 §5, PRJ-09 §2). The bundle is built before the loop; the timing is the rules alone.

package conc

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

// BenchmarkDetectConc runs the conc rules over the recorded goroutine profile, dump and goroutineleak profile of goleak-http (go1.27).
func BenchmarkDetectConc(b *testing.B) {
	const prog = "goleak-http"
	gor := testprog.LoadRecorded(b, prog, report.KindGoroutine, "go1.27")
	dump, err := os.ReadFile(filepath.Join("testdata", prog+".goroutine.go1.27.dump.txt"))
	if err != nil {
		b.Fatal(err)
	}
	gor.Text = dump
	leak := testprog.LoadRecorded(b, prog, report.KindGoroutineLeak, "go1.27")
	bun, err := analysis.Load([]analysis.Input{gor, leak}, analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour},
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
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := detector.Run(context.Background(), ds, bun, th); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(fs)), "findings")
}
