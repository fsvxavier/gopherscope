// File main.go holds the chan-unbuffered sample: the defective version sends on an unbuffered channel to a slow consumer, so the producers
// wait on the send; the corrected version buffers the channel, speeds the consumer up and paces the producers (PRJ-08 §3, RFC-0006 §9 T6).

package chanunbuffered

import (
	"context"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// producers is how many goroutines send; slow and fast are the time the consumer takes per item in each version; pace is the pause of a
// paced producer between two sends. With four producers and a consumer at 5 ms an item, the producers wait about three windows in total.
const (
	producers = 4
	slow      = 5 * time.Millisecond
	fast      = time.Millisecond
	pace      = 10 * time.Millisecond
)

// run is the defective version: the producers send as fast as they can on an unbuffered channel, and the consumer drains it slowly. The
// channel is closed after the producers return, so the consumer reads every send that is pending when the window ends.
func run(ctx context.Context) {
	ch := make(chan int)
	var wg sync.WaitGroup
	for range producers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ctx.Err() == nil; i++ {
				ch <- i // gopherscope:expect conc.channel_block
			}
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for range ch {
		time.Sleep(slow)
	}
}

// fixed is the corrected version: a buffer absorbs the producers, the consumer takes an item in 1 ms, and each producer waits 10 ms
// between sends. The one consumer waits for items for part of the window, which is one window at most, so its wait does not pass the limit.
func fixed(ctx context.Context) {
	ch := make(chan int, 64)
	var wg sync.WaitGroup
	for range producers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ctx.Err() == nil; i++ {
				ch <- i
				time.Sleep(pace)
			}
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for range ch {
		time.Sleep(fast)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "chan-unbuffered",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/chanunbuffered/main.go",
	})
}
