// File main.go holds the workerpool sample: a fixed pool of workers, idle on a receive for the whole window, that stops when the
// window ends. The workers stay reachable through the jobs channel while the window runs, so the runtime does not call them leaked.
// It has no defect, so it has no marker, and its corrected version is the same code.

package workerpool

import (
	"context"
	"sync"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// Workers is the size of the pool; each one is idle, parked on the receive of jobs, for the whole window. The tests read it to check
// that the dump shows the whole pool (RFC-0006 §9 T3).
const Workers = 20

// run starts the pool, waits for the window to end, then closes jobs so the workers return before run does.
func run(ctx context.Context) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
			}
		}()
	}
	<-ctx.Done()
	close(jobs)
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "workerpool",
		Run:    run,
		Fixed:  run,
		Source: "internal/testprog/workerpool/main.go",
	})
}
