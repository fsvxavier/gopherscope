// File demo_rt.go holds the runtime loads of the -demo mode (RFC-0017 §5 R9): rt.gc_latency and rt.sched_latency, copied from the samples of
// internal/testprog/gcheavy and oversub (RFC-0008 §9 T4 and T5), because those codes have no problem-* example and the planted defect must
// stay in package main (ADR-0021 item 4). Each load runs until its context ends and puts back what it changed.

package main

import (
	"context"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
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
// (internal/testprog/oversub, RFC-0008 §9 T5). demoSchedGroups is how many goroutines wait on the same line, and
// demoSchedTick how long each of their waits lasts.
const (
	demoSchedProcs   = 2
	demoSchedWorkers = 64
	demoSchedGroups  = 16
	demoSchedTick    = 100 * time.Millisecond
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
// turn many times (internal/testprog/oversub). The workers are split in demoSchedGroups groups, each started and watched by
// demoSchedGroup. GOMAXPROCS is put back when the load ends.
//
// The groups are the one change from the sample: rt.sched_latency points to the longest blocked wait of the program that has a user frame
// (detector/rt/sched.go, RFC-0008 §10.1), and the session itself waits in Run for the whole window. Waits on the same line add up, so the
// groups that wait on one line outweigh that single wait (RFC-0017 §10.1, 2026-11-30). A goroutine blocked since before the trace counts
// only from a point inside the window, so each group blocks again every demoSchedTick instead of once.
func demoSchedLatency(ctx context.Context, done func()) {
	defer done()
	prev := runtime.GOMAXPROCS(demoSchedProcs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for i := 0; i < demoSchedGroups; i++ {
		wg.Add(1)
		go demoSchedGroup(ctx, wg.Done)
	}
	wg.Wait()
}

// demoSchedGroup starts demoSchedWorkers/demoSchedGroups workers of CPU work, waits on a ticker of demoSchedTick until ctx ends, and then
// waits for the workers. The wait on the ticker is the line the report points to.
func demoSchedGroup(ctx context.Context, done func()) {
	defer done()
	var wg sync.WaitGroup
	for i := 0; i < demoSchedWorkers/demoSchedGroups; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				atomic.StoreUint64(&demoSchedSink, demoSchedSpin())
			}
		}()
	}
	tick := time.NewTicker(demoSchedTick)
	defer tick.Stop()
	for ctx.Err() == nil {
		select { // gopherscope:expect rt.sched_latency
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	wg.Wait()
}
