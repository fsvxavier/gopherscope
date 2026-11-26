// File main.go holds the goleak-chan sample: the defective version leaves one goroutine blocked on a send for each step, on a channel
// that nothing else can reach, so the runtime proves the leak (ADR-0008 §2). The corrected version lets each goroutine leave on the
// context, so nothing stays blocked when the window ends (PRJ-08 §3).

package goleakchan

import (
	"context"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// step is the period between two goroutines; 10 ms gives about 200 blocked goroutines in a 2 s window.
const step = 10 * time.Millisecond

// run is the defective version: each goroutine sends on its own channel, which only it can reach, so it stays blocked after the window.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		ch := make(chan int)
		go func() {
			ch <- 1 // gopherscope:expect conc.goroutine_leak
		}()
		time.Sleep(step)
	}
}

// fixed is the corrected version: each goroutine also waits on the context, so it leaves when the window ends.
func fixed(ctx context.Context) {
	for ctx.Err() == nil {
		ch := make(chan int)
		go func() {
			select {
			case ch <- 1:
			case <-ctx.Done():
			}
		}()
		time.Sleep(step)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "goleak-chan",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/goleakchan/main.go",
	})
}
