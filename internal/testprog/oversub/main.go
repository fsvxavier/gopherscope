// File main.go holds the oversub sample: 64 goroutines of CPU work on GOMAXPROCS 2, and its corrected version with a pool of two
// workers (RFC-0008 §9 T5; PRJ-08 §3). GOMAXPROCS is set for the run and put back when it ends.

package oversub

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// procs is the GOMAXPROCS of the sample, the same on every machine (RFC-0008 §10.1).
const procs = 2

// sink keeps the result of the work so that the compiler cannot drop it.
var sink uint64

// spin is one step of CPU work, about the same on every run.
func spin() uint64 {
	var s uint64 = 1
	for i := 0; i < 1<<14; i++ {
		s = s*6364136223846793005 + 1442695040888963407
	}
	return s
}

// run is the defective version: 64 goroutines that never stop compete for two processors, so each waits for its turn many times.
// The marked line starts the goroutines.
func run(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ { // gopherscope:expect rt.sched_latency
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				atomic.StoreUint64(&sink, spin())
			}
		}()
	}
	wg.Wait()
}

// fixed is the corrected version: a pool of GOMAXPROCS-1 workers, so one processor is left free for the goroutines of the session and
// of the runtime, which would otherwise wait for a processor that two workers never give up (RFC-0008 §10.1, BE-F5-013 ramo A).
func fixed(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for i := 0; i < procs-1; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				atomic.StoreUint64(&sink, spin())
			}
		}()
	}
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "oversub",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/oversub/main.go",
		Procs:  2,
	})
}
