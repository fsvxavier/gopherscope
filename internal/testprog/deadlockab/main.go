// File main.go holds the deadlock-ab sample: two goroutines take two mutexes in opposite orders and stay blocked on each other, and fifty
// more wait for the first mutex behind them. The marked line is the wait of those fifty. The corrected version takes the mutexes in one
// order and each goroutine ends, so nothing stays blocked (PRJ-08 §3).

package deadlockab

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// victims is the number of goroutines that wait for the first mutex behind the pair.
const victims = 50

// step is the time the pair waits between its two locks, so that each one holds its first mutex before the other asks for it.
const step = 20 * time.Millisecond

// run is the defective version: the first goroutine takes a then b, the second takes b then a, so they deadlock. The victims start after
// that, and wait for a, which the first goroutine holds for good. run returns at once: the window belongs to the harness, and a goroutine
// of run parked on the context would be one more stuck goroutine of the sample.
func run(context.Context) {
	var a, b sync.Mutex
	var done atomic.Int64 // counts the critical sections that run; the ones that deadlock never reach it
	go func() {
		a.Lock()
		time.Sleep(step)
		b.Lock()
		done.Add(1)
		b.Unlock()
		a.Unlock()
	}()
	go func() {
		b.Lock()
		time.Sleep(step)
		a.Lock()
		done.Add(1)
		a.Unlock()
		b.Unlock()
	}()
	time.Sleep(2 * step)
	for i := 0; i < victims; i++ {
		go func() {
			a.Lock() // gopherscope:expect conc.deadlock
			done.Add(1)
			a.Unlock()
		}()
	}
}

// fixed is the corrected version: every goroutine takes a before b, so none of them waits for a mutex that another one holds for ever,
// and each one ends before the window does. It returns once they have all ended.
func fixed(context.Context) {
	var a, b sync.Mutex
	var done atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < victims+2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.Lock()
			b.Lock()
			done.Add(1)
			b.Unlock()
			a.Unlock()
		}()
	}
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "deadlock-ab",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/deadlockab/main.go",
	})
}
