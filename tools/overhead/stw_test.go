// File stw_test.go measures the stop-the-world pauses that one goroutine session causes in the process (PRJ-09 §2, BE-F4-008). The session
// goes through the public Scope.Run, as the product does, and the pauses are read from runtime/metrics before and after the loop.

package main

import (
	"context"
	"fmt"
	"runtime/metrics"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// stwMetric is the total pause of the non-GC stop-the-world events: from the decision to stop until the world starts again. A goroutine
// session falls in this class, since the goroutine profile stops the world (runtime/mprof.go).
const stwMetric = "/sched/pauses/total/other:seconds"

// pauseHist is the histogram of stwMetric at one instant: counts[i] pauses fell in [bounds[i], bounds[i+1]).
type pauseHist struct {
	counts []uint64
	bounds []float64
}

// readPauses copies the histogram of stwMetric now, because runtime/metrics reuses the slices of a read.
func readPauses() pauseHist {
	s := []metrics.Sample{{Name: stwMetric}}
	metrics.Read(s)
	h := s[0].Value.Float64Histogram()
	return pauseHist{counts: append([]uint64(nil), h.Counts...), bounds: append([]float64(nil), h.Buckets...)}
}

// pauseDelta returns the number of pauses between two readings, and the lower and upper bound of their total time in seconds. A pause is
// known only to the bucket it fell in: its time is between the bucket's lower and upper bounds. An open upper bound (+Inf) leaves the
// upper total unbounded, and that is reported as +Inf, not as a guess.
func pauseDelta(before, after pauseHist) (n uint64, lo, hi float64) {
	for i := range after.counts {
		c := after.counts[i] - before.counts[i]
		if c == 0 {
			continue
		}
		n += c
		l, u := after.bounds[i], after.bounds[i+1]
		lo += float64(c) * max(l, 0)
		hi += float64(c) * u
	}
	return n, lo, hi
}

// startGoroutines starts n goroutines that stay blocked until the returned function is called, so each profile sees n goroutines.
func startGoroutines(n int) func() {
	ch := make(chan struct{})
	for range n {
		go func() { <-ch }()
	}
	return func() { close(ch) }
}

// BenchmarkGoroutineSessionSTW runs one goroutine session per operation with 1k, 10k and 100k goroutines alive. It reports the pauses
// per operation and the bounds of their total time per operation, in nanoseconds. The 100k row is the threshold of the page warning
// (PRJ-09 §2).
func BenchmarkGoroutineSessionSTW(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("goroutines=%d", n), func(b *testing.B) {
			stop := startGoroutines(n)
			b.Cleanup(stop)
			sc, err := gopherscope.New(gopherscope.WithService("overhead"))
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = sc.Close() })
			rc := collector.Recipe{Name: "solo-goroutine", Window: time.Second, Kinds: []report.Kind{report.KindGoroutine}}
			before := readPauses()
			for b.Loop() {
				if _, err := sc.Run(context.Background(), rc); err != nil {
					b.Fatal(err)
				}
			}
			reportPauses(b, before, readPauses())
		})
	}
}

// BenchmarkGoroutineControlSTW runs the same loop with no session, with the same goroutines alive. Its pauses are the contamination of the
// harness (for example the testing package reading the memory stats); compare them with the session pauses/op.
func BenchmarkGoroutineControlSTW(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("goroutines=%d", n), func(b *testing.B) {
			stop := startGoroutines(n)
			b.Cleanup(stop)
			before := readPauses()
			for b.Loop() {
			}
			reportPauses(b, before, readPauses())
		})
	}
}

// reportPauses writes the pauses of one run as custom metrics: count per operation and the bounds of the total per operation.
func reportPauses(b *testing.B, before, after pauseHist) {
	b.Helper()
	n, lo, hi := pauseDelta(before, after)
	ops := float64(b.N)
	b.ReportMetric(float64(n)/ops, "pauses/op")
	b.ReportMetric(lo*1e9/ops, "stwlo-ns/op")
	b.ReportMetric(hi*1e9/ops, "sthi-ns/op")
}
