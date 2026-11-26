// File main.go holds the churn sample: the defective version builds a slice from empty on every round, so each round allocates the arrays
// of each growth in runtime.growslice and keeps none of them; the corrected version allocates the buffer once and reuses it (PRJ-08 §3).

package churn

import (
	"context"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// size is the number of elements built on each round; the last growth of a round is about 128 KiB.
const size = 16 << 10

// Sink keeps the last round alive, so the compiler cannot drop the work; it holds one round at most.
var Sink []int

// run is the defective version: each round appends from empty, so it grows the array again and again.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		var buf []int
		for i := range size {
			buf = append(buf, i) // gopherscope:expect mem.alloc_churn
		}
		Sink = buf
	}
}

// fixed is the corrected version: the buffer is allocated once with make and its length is reset on each round.
func fixed(ctx context.Context) {
	buf := make([]int, 0, size)
	for ctx.Err() == nil {
		buf = buf[:0]
		for i := range size {
			buf = append(buf, i)
		}
	}
	Sink = buf
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "churn",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/churn/main.go",
	})
}
