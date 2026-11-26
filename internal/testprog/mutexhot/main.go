// File main.go holds the mutex-hot sample: the defective version sleeps while it holds the lock, so each goroutine waits for the others,
// and the corrected version sleeps outside the lock and holds it only for the update (PRJ-08 §3, RFC-0006 §9 T5).

package mutexhot

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// workers is how many goroutines contend for the mutex; hold is how long the defective critical section sleeps. Sixteen goroutines on
// a 2 ms hold keep the lock busy for the whole window, so the wait of the others is near 15 windows.
const (
	workers = 16
	hold    = 2 * time.Millisecond
)

// run is the defective version: each goroutine sleeps while it holds the lock, so the others queue behind it.
func run(ctx context.Context) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				mu.Lock()
				time.Sleep(hold)
				mu.Unlock() // gopherscope:expect conc.mutex_contention
			}
		}()
	}
	wg.Wait()
}

// fixed is the corrected version: the sleep is outside the lock, and the lock covers only the update, so the contention is rare.
func fixed(ctx context.Context) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	var n atomic.Int64
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				time.Sleep(hold)
				mu.Lock()
				n.Add(1)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "mutex-hot",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/mutexhot/main.go",
	})
}
