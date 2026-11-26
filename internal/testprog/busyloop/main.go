// File main.go holds the busyloop sample: a planted busy loop that the harness profiles live, and its corrected version that
// waits on a time.Ticker between short bursts of work (PRJ-08 §3; RFC-0004 §9 T6).

package busyloop

import (
	"context"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// Spin keeps one core busy until ctx ends, and returns its counter. It is the planted defect: the marked line takes nearly all
// the samples, and nothing in the loop waits, so the goroutine never parks (RFC-0004 §5 R6).
// The loop checks ctx once every 65536 rounds, so a window ends within microseconds of its deadline.
// Rule source: RFC-0003 §5 R7 and PRJ-08 §3 (sample with the defect).
//
//go:noinline
func Spin(ctx context.Context) uint64 {
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407 // gopherscope:expect cpu.busy_loop
		}
	}
	return n
}

// run is the defective version: all its CPU time goes to Spin until the window ends.
func run(ctx context.Context) {
	runtime.KeepAlive(Spin(ctx))
}

// fixed is the corrected version: it does the same arithmetic in bounded bursts, one per millisecond tick, and waits for the
// ticker in between, so the goroutine is idle most of the window.
func fixed(ctx context.Context) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	var n uint64
	for {
		select {
		case <-ctx.Done():
			runtime.KeepAlive(n)
			return
		case <-ticker.C:
			for i := 0; i < 1<<16; i++ {
				n = n*6364136223846793005 + 1442695040888963407
			}
		}
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "busyloop",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/busyloop/main.go",
	})
}
