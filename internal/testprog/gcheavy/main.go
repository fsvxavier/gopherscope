// File main.go holds the gcheavy sample: a loop of short-lived allocations over a large live set with GOGC=10, and its corrected
// version that reuses the buffers from a sync.Pool (RFC-0008 §9 T4; PRJ-08 §3). GOGC is set for the run and put back when it ends.

package gcheavy

import (
	"context"
	"runtime"
	"runtime/debug"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// keep holds the last buffer, so that the allocation is not dropped by the compiler. Only one goroutine writes it.
var keep []byte

// build returns 1<<16 pointers to 64-byte objects: a live set that each collection has to mark.
func build() []*[64]byte {
	out := make([]*[64]byte, 1<<16)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// run is the defective version: each step allocates a new 512-byte buffer, so the collector runs for most of the time. The marked line
// is the allocation that the report must name.
func run(ctx context.Context) {
	prev := debug.SetGCPercent(10)
	defer debug.SetGCPercent(prev)
	live := build()
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			keep = make([]byte, 512) // gopherscope:expect rt.gc_latency
		}
	}
	runtime.KeepAlive(keep)
	runtime.KeepAlive(live)
}

// fixed is the corrected version: the buffer is allocated once and reused by every step, so the loop allocates nothing. It does not
// use a sync.Pool: under the race detector a Pool drops a part of its Puts on purpose, and the corrected version would allocate
// again (RFC-0008 §10.1, 2026-11-27).
func fixed(ctx context.Context) {
	prev := debug.SetGCPercent(10)
	defer debug.SetGCPercent(prev)
	live := build()
	buf := make([]byte, 512)
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			buf[0]++
		}
	}
	keep = buf
	runtime.KeepAlive(live)
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "gcheavy",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/gcheavy/main.go",
		Procs:  0,
	})
}
