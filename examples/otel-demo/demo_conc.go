// File demo_conc.go holds the concurrency loads of the demonstration (RFC-0017 §5 R9): one function per code, copied from the problem-conc-*
// examples (RFC-0016 §3) or, for conc.low_parallelism, from internal/testprog/serial, because the planted defect must stay in package main
// (ADR-0021 item 4, RFC-0016 I4). Each load runs until its context ends, releases what it kept before it returns, and carries the marker
// on the line that the finding must point to.

package main

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// demoVictims is how many goroutines wait in demoDeadlock. The wait is a select between a channel that nothing writes and ctx.Done(), which
// RFC-0006 §5 R3 counts as a synchronization wait (RFC-0017 §5 R9, item 1).
const demoVictims = 200

// demoDeadlock parks demoVictims goroutines in a select until ctx ends, so that all of them wait for a synchronization for the whole window
// (RFC-0006 §5 R3). The select is the line the report points to.
func demoDeadlock(ctx context.Context, done func()) {
	defer done()
	never := make(chan struct{})
	var wg sync.WaitGroup
	for range demoVictims {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select { // gopherscope:expect conc.deadlock
			case <-never:
			case <-ctx.Done():
			}
		}()
	}
	wg.Wait()
}

// demoSend sends on a channel that nothing receives, so its goroutine stays blocked until the load receives from the channel (problem-conc-goroutine-leak).
func demoSend(ch chan<- int) {
	ch <- 1 // gopherscope:expect conc.goroutine_leak
}

// demoGoroutineLeak starts one goroutine for each step, each blocked on a send, until ctx ends. Then it receives from each channel, which
// lets the goroutines end before the load returns (RFC-0017 §5 R9, item 1).
func demoGoroutineLeak(ctx context.Context, done func()) {
	defer done()
	var chans []chan int
	for ctx.Err() == nil {
		ch := make(chan int)
		chans = append(chans, ch)
		go demoSend(ch)
		time.Sleep(5 * time.Millisecond)
	}
	for _, ch := range chans {
		<-ch
	}
}

// demoReaders is how many goroutines block in a read at once: max(200, 25*GOMAXPROCS), so that the threads they create pass the
// threshold on any machine (problem-conc-thread-creation).
var demoReaders = max(200, 25*runtime.GOMAXPROCS(0))

// demoBlockRead is the defect: a blocking read on a raw file descriptor, which holds its system thread until the pipe is written.
func demoBlockRead(fd int) {
	var b [1]byte
	_, _ = syscall.Read(fd, b[:]) // gopherscope:expect conc.thread_creation
}

// demoThreadCreation runs demoReaders readers that block in the kernel until ctx ends. Then it writes one byte to each, so that all of them
// return, and closes the pipe.
func demoThreadCreation(ctx context.Context, done func()) {
	defer done()
	var fds [2]int
	if err := syscall.Pipe(fds[:]); err != nil {
		return
	}
	var wg sync.WaitGroup
	for range demoReaders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			demoBlockRead(fds[0])
		}()
	}
	<-ctx.Done()
	_, _ = syscall.Write(fds[1], make([]byte, demoReaders))
	wg.Wait()
	_ = syscall.Close(fds[0])
	_ = syscall.Close(fds[1])
}

// demoProducers is how many goroutines send in demoChannelBlock; demoSlow is the time the consumer takes for each item (problem-conc-channel-block).
const (
	demoProducers = 4
	demoSlow      = 5 * time.Millisecond
)

// demoProduce sends as fast as it can on an unbuffered channel until ctx ends, so each send waits for the consumer. The send is the line
// the report points to.
func demoProduce(ctx context.Context, ch chan<- int) {
	for i := 0; ctx.Err() == nil; i++ {
		ch <- i // gopherscope:expect conc.channel_block
	}
}

// demoChannelBlock runs the producers against a slow consumer until ctx ends. It closes the channel after the producers have returned, so the
// consumer ends too.
func demoChannelBlock(ctx context.Context, done func()) {
	defer done()
	ch := make(chan int)
	var producers sync.WaitGroup
	for range demoProducers {
		producers.Add(1)
		go func() {
			defer producers.Done()
			demoProduce(ctx, ch)
		}()
	}
	consumed := make(chan struct{})
	go func() {
		defer close(consumed)
		for range ch {
			time.Sleep(demoSlow)
		}
	}()
	producers.Wait()
	close(ch)
	<-consumed
}

// demoWorkers is how many goroutines contend for the mutex of demoMutexContention; demoHold is how long each one sleeps while it holds it
// (problem-conc-mutex-contention).
const (
	demoWorkers = 16
	demoHold    = 2 * time.Millisecond
)

// demoCritical sleeps while it holds mu, so the other workers queue behind it. Its Unlock is the line the report points to.
func demoCritical(ctx context.Context, mu *sync.Mutex) {
	for ctx.Err() == nil {
		mu.Lock()
		time.Sleep(demoHold)
		mu.Unlock() // gopherscope:expect conc.mutex_contention
	}
}

// demoMutexContention runs demoWorkers workers on one mutex until ctx ends, and returns when all of them have ended.
func demoMutexContention(ctx context.Context, done func()) {
	defer done()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range demoWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			demoCritical(ctx, &mu)
		}()
	}
	wg.Wait()
}

// demoSerialProcs is the GOMAXPROCS of demoLowParallelism and the number of its workers. With 16 the defect uses about 0.13 of the
// processors (internal/testprog/serial, RFC-0008 §9 T3).
const demoSerialProcs = 16

// demoSerialSink keeps the result of the work alive; only demoLowParallelism writes it.
var demoSerialSink uint64

// demoSerialSpin is one step of work: a fixed count of multiplications, about the same on every run.
func demoSerialSpin() uint64 {
	var s uint64 = 1
	for i := 0; i < 1<<12; i++ {
		s = s*6364136223846793005 + 1442695040888963407
	}
	return s
}

// demoSerialWork takes the global lock, does one step and releases it. The lock is the one the report names (internal/testprog/serial).
func demoSerialWork(mu *sync.Mutex) {
	mu.Lock() // gopherscope:expect conc.low_parallelism
	atomic.StoreUint64(&demoSerialSink, demoSerialSpin())
	mu.Unlock()
}

// demoLowParallelism runs demoSerialProcs workers that queue on one global mutex until ctx ends, with GOMAXPROCS set to demoSerialProcs
// for the load and put back when it ends.
func demoLowParallelism(ctx context.Context, done func()) {
	defer done()
	prev := runtime.GOMAXPROCS(demoSerialProcs)
	defer runtime.GOMAXPROCS(prev)
	var global sync.Mutex
	var wg sync.WaitGroup
	for range demoSerialProcs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				demoSerialWork(&global)
			}
		}()
	}
	wg.Wait()
}
