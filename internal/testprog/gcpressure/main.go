// File main.go holds the gcpressure sample: a planted allocation loop that the harness profiles live, and its corrected version that
// allocates nothing in its loop (RFC-0004 §9 T4; PRJ-08 §3).

package gcpressure

import (
	"context"
	"runtime"
	"sort"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// sink keeps each allocation alive until the next one, so that the compiler cannot drop it.
var sink []byte

// live is a set of small objects that stays reachable for the whole run: each collection has to mark it, so the collector has work
// that grows with the heap, as in a service with a large working set.
var live = build()

// build returns 1<<18 pointers to 64-byte objects.
func build() []*[64]byte {
	out := make([]*[64]byte, 1<<18)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// run is the defective version: each round allocates a new slice of 256 bytes and drops it, so the time goes to mallocgc and to the
// collector that runs behind it. The marked line is the allocation that the analysis must name.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			sink = make([]byte, 256) // gopherscope:expect cpu.gc_pressure
		}
	}
	runtime.KeepAlive(sink)
	runtime.KeepAlive(live)
}

// fixed is the corrected version: it allocates its buffer once, before the loop, and keeps the window busy sorting it, so the loop
// allocates nothing and the collector has nothing to do.
func fixed(ctx context.Context) {
	data := make([]int, 1<<14)
	for ctx.Err() == nil {
		sort.Ints(data)
	}
	runtime.KeepAlive(data)
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "gcpressure",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/gcpressure/main.go",
	})
}
