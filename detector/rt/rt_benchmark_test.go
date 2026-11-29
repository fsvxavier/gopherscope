// File rt_benchmark_test.go measures the runtime rules over a recorded execution trace (PRJ-08 §5, PRJ-09 §2). The bundle is built before
// the loop; the timing is the rules alone.

package rt

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// BenchmarkDetectRT runs the rt rules over the recorded trace of serial (go1.27), which gives the scheduling and parallelism rules a session.
func BenchmarkDetectRT(b *testing.B) {
	data, err := os.ReadFile(filepath.Join("testdata", "recorded", "go1.27", "serial.trace"))
	if err != nil {
		b.Fatal(err)
	}
	bun, err := analysis.Load([]analysis.Input{{Kind: report.KindTrace, Name: "trace", Data: data}}, analysis.Meta{GOMAXPROCS: 8},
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
