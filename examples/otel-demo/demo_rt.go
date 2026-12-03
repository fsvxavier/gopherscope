// File demo_rt.go holds the runtime loads of the demonstration (RFC-0017 §5 R9): rt.gc_latency and rt.sched_latency, copied from the samples of
// internal/testprog/gcheavy and oversub (RFC-0008 §9 T4 and T5), because those codes have no problem-* example and the planted defect must
// stay in package main (ADR-0021 item 4). Each load runs until its context ends and puts back what it changed.

package main

import (
	"context"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// demoLatencyLive returns 1<<16 pointers to 64-byte objects: the live set that each collection of demoGCLatency has to mark.
func demoLatencyLive() []*[64]byte {
	out := make([]*[64]byte, 1<<16)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// demoGCKeep holds the last buffer of demoGCLatency, so that the allocation is not dropped; only that load writes it.
var demoGCKeep []byte

// demoGCLatency allocates a new 512-byte buffer on each step, with GOGC at 10 and a live set, so the collector runs for most of the time
// (internal/testprog/gcheavy). The allocation is the line the report must name. GOGC is put back when the load ends.
func demoGCLatency(ctx context.Context, done func()) {
	defer done()
	prev := debug.SetGCPercent(10)
	defer debug.SetGCPercent(prev)
	live := demoLatencyLive()
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			demoGCKeep = make([]byte, 512) // gopherscope:expect rt.gc_latency
		}
	}
	runtime.KeepAlive(demoGCKeep)
	runtime.KeepAlive(live)
}

// demoSchedProcs is the GOMAXPROCS of demoSchedLatency and demoSchedWorkers the number of goroutines that compete for it
// (internal/testprog/oversub, RFC-0008 §9 T5).
const (
	demoSchedProcs   = 2
	demoSchedWorkers = 64
)

// demoSchedSink keeps the result of the work alive; the workers of demoSchedLatency write it.
var demoSchedSink uint64

// demoSchedSpin is one step of CPU work, about the same on every run.
func demoSchedSpin() uint64 {
	var s uint64 = 1
	for i := 0; i < 1<<14; i++ {
		s = s*6364136223846793005 + 1442695040888963407
	}
	return s
}

// demoSchedLatency runs demoSchedWorkers goroutines of CPU work until ctx ends, on demoSchedProcs processors, so each one waits for its
// turn many times (internal/testprog/oversub). rt.sched_latency places the problem on the function of the load, which is the user code
// with the most ready wait (detector/rt/sched.go, RFC-0008 §5 R2, BE-F5-013). GOMAXPROCS is put back when the load ends.
func demoSchedLatency(ctx context.Context, done func()) {
	defer done()
	prev := runtime.GOMAXPROCS(demoSchedProcs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for range demoSchedWorkers {
		wg.Add(1)
		go func() { // gopherscope:expect rt.sched_latency
			defer wg.Done()
			for ctx.Err() == nil {
				atomic.StoreUint64(&demoSchedSink, demoSchedSpin())
			}
		}()
	}
	wg.Wait()
}
