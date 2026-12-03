// File main.go holds the hotpath sample: a planted CPU hot loop that the harness profiles live, and its corrected version (PRJ-08 §3).

package hotpath

import (
	"context"
	"runtime"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// Hot spins a multiplicative generator until ctx ends, and returns its state.
// It is the planted defect: the marked line is the one that the analysis must point to.
// Each round of the inner loop is one multiply and one add, so nearly every sample lands on the marked line.
// The loop checks ctx once every 65536 rounds, so a window ends within microseconds of its deadline.
// Hot returns its state, so that run can use it.
// Run keeps the state alive with runtime.KeepAlive; without that use, the compiler could drop the loop.
// Then the sample profiles the loop it was built for, not an empty function.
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

// hotDepth is the number of calls between run and Hot. It is more than cpu.busy_max_depth (4, RFC-0004 §5 R6), so the stack
// below the loop is too deep for cpu.busy_loop, and cpu.hot_path is the only rule that reports the samples. Without it the
// loop, which spends 1.1 cores in a shallow stack, would be reported as a busy loop and claimed away from cpu.hot_path (R7).
const hotDepth = 6

// deep calls Hot through n frames of its own, so that the stack below Hot is hotDepth deep. It is kept out of line.
//
//go:noinline
func deep(ctx context.Context, n int) uint64 {
	if n == 0 {
		return Hot(ctx)
	}
	return deep(ctx, n-1)
}

// run is the defective version: all its CPU time goes to Hot, through hotDepth frames, until the window ends.
func run(ctx context.Context) {
	x := deep(ctx, hotDepth)
	runtime.KeepAlive(x) // the result is used, so that the compiler keeps the loop
}

// fixed is the corrected version: it does the same arithmetic once, in a bounded loop outside any hot path, then waits for the window to end.
func fixed(ctx context.Context) {
	x := uint64(1)
	for i := 0; i < 1<<16; i++ {
		x = x*6364136223846793005 + 1442695040888963407
	}
	runtime.KeepAlive(x)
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
