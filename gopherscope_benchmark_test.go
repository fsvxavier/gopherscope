// File gopherscope_benchmark_test.go measures the whole analysis of a session, from the profiles to the report (PRJ-08 §5, PRJ-09 §2).
// The profiles are read before the loop; the loop is Scope.Analyze alone, with no collection.

package gopherscope

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// BenchmarkAnalyzeFull analyzes the recorded cpu and allocs profiles of gcpressure (go1.27), the largest set of one program in the fixtures.
func BenchmarkAnalyzeFull(b *testing.B) {
	cpu, err := os.ReadFile("detector/cpu/testdata/gcpressure.cpu.go1.27.pprof")
	if err != nil {
		b.Fatal(err)
	}
	allocs, err := os.ReadFile("detector/cpu/testdata/gcpressure.allocs.go1.27.pprof")
	if err != nil {
		b.Fatal(err)
	}
	in := []analysis.Input{
		{Kind: report.KindCPU, Name: "cpu", Data: cpu, Duration: 2 * time.Second},
		{Kind: report.KindAllocs, Name: "allocs", Data: allocs},
	}
	s, err := New(WithService("bench"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	b.SetBytes(int64(len(cpu) + len(allocs)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Analyze(context.Background(), in); err != nil {
			b.Fatal(err)
		}
	}
}
