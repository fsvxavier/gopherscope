// File main.go holds the serial sample: sixteen workers that queue on one global mutex, and its corrected version with a lock per worker
// (RFC-0008 §9 T3; PRJ-08 §3). GOMAXPROCS is fixed at 16 for the run and put back when it ends, so the use of the processors does not
// depend on the machine.

package serial

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// procs is the GOMAXPROCS of the sample, the same on every machine, and the number of workers (RFC-0008 §10.1). With 16 the
// defective version uses about 0.13 of the processors and the corrected one about 1, so the threshold of 0.30 has room on both sides.
const procs = 16

// sink keeps the result of the work so that the compiler cannot drop it.
var sink uint64

// spin is the work of one step, about the same on every run: a fixed count of multiplications.
func spin() uint64 {
	var s uint64 = 1
	for i := 0; i < 1<<12; i++ {
		s = s*6364136223846793005 + 1442695040888963407
	}
	return s
}

// run is the defective version: each worker takes the global lock before the work, so only one worker runs at a time. The marked line
// is the lock that the analysis must name.
func run(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var global sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < procs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				work(&global)
			}
		}()
	}
	wg.Wait()
}

// work takes mu, does one step of the work and releases mu. The lock is the one the report names.
func work(mu *sync.Mutex) {
	mu.Lock() // gopherscope:expect conc.low_parallelism
	atomic.StoreUint64(&sink, spin())
	mu.Unlock()
}

// fixed is the corrected version: each worker has its own lock, so the steps of different workers do not wait for each other.
func fixed(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for w := 0; w < procs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var own sync.Mutex
			for ctx.Err() == nil {
				work(&own)
			}
		}()
	}
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "serial",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/serial/main.go",
		Procs:  16,
	})
}
