// File analysis_benchmark_test.go measures the cost of analysis.Load, which parses one profile and builds its views (PRJ-09 §2, PRJ-08 §5).
// The profile is read before the loop, so the timing holds only the analysis; SetBytes turns it into MB/s for each profile size.

package analysis_test

import (
	"os"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// benchLoad analyzes the profile of kind k read from path in a loop and reports its size as bytes per operation.
func benchLoad(b *testing.B, k report.Kind, path string) {
	b.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	benchLoadData(b, k, data)
}

// benchLoadData analyzes the bytes of one profile of kind k in a loop; the size of data is the bytes per operation.
func benchLoadData(b *testing.B, k report.Kind, data []byte) {
	b.Helper()
	in := []analysis.Input{{Kind: k, Name: string(k), Data: data}}
	meta := analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour}
	opts := analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := analysis.Load(in, meta, opts); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkLoadCPU analyzes a recorded cpu profile.
func BenchmarkLoadCPU(b *testing.B) { benchLoad(b, report.KindCPU, "testdata/cpu.go1.27.pprof") }

// BenchmarkLoadHeap analyzes a recorded heap profile.
func BenchmarkLoadHeap(b *testing.B) { benchLoad(b, report.KindHeap, "testdata/heap.go1.27.pprof") }

// BenchmarkLoadGoroutine analyzes a recorded goroutine profile; it comes from the conc fixtures, since analysis has none.
func BenchmarkLoadGoroutine(b *testing.B) {
	benchLoad(b, report.KindGoroutine, "../detector/conc/testdata/goleak-http.goroutine.go1.27.pprof")
}
