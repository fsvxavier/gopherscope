// File main.go holds the hotpath sample: a planted CPU hot loop that the harness profiles live, and its corrected version (PRJ-08 §3).

package hotpath

import (
	"context"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// sink keeps the result of each run alive, so that the compiler cannot remove the loop.
var sink uint64

// Hot spins a multiplicative generator until ctx ends, and returns its state.
// It is the planted defect: the marked line is the one that the analysis must point to.
// Each round of the inner loop is one multiply and one add, so nearly every sample lands on the marked line.
// The loop checks ctx once every 65536 rounds, so a window ends within microseconds of its deadline.
// The result is returned so that the caller can keep it; run stores it in sink.
// The sample is built with the optimizer on and without inlining, so that Hot stays a frame of its own.
// Rule source: RFC-0003 §5 R7 and PRJ-08 §3 (sample with the defect).
//
//go:noinline
func Hot(ctx context.Context) uint64 {
	x := uint64(1)
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			x = x*6364136223846793005 + 1442695040888963407 // gopherscope:expect cpu.hot_path
		}
	}
	return x
}

// run is the defective version: all its CPU time goes to Hot until the window ends.
func run(ctx context.Context) {
	sink = Hot(ctx)
}

// fixed is the corrected version: it does the same arithmetic once, in a bounded loop outside any hot path, then waits for the window to end.
func fixed(ctx context.Context) {
	x := uint64(1)
	for i := 0; i < 1<<16; i++ {
		x = x*6364136223846793005 + 1442695040888963407
	}
	sink = x
	<-ctx.Done()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "hotpath",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/hotpath/main.go",
	})
}
