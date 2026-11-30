// File main.go holds the escape sample: the defective version returns a 16-byte struct by pointer, so every call allocates it on the heap;
// the corrected version returns the struct by value, which stays in the caller's frame (PRJ-08 §3).

package escape

import (
	"context"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// item is a small struct: two ints, 16 bytes.
type item struct{ ID, N int }

// SinkP and SinkV keep the last result alive, so the compiler cannot drop the work.
var (
	SinkP *item
	SinkV item
)

// newItem returns a pointer to a new item; the noinline keeps the allocation in this function, as a frame of its own.
//
//go:noinline
func newItem(id int) *item {
	return &item{ID: id} // gopherscope:expect mem.heap_escape
}

// newValue returns the item by value.
//
//go:noinline
func newValue(id int) item {
	return item{ID: id}
}

// run is the defective version: each round allocates an item on the heap.
func run(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		SinkP = newItem(i)
	}
}

// fixed is the corrected version: each round returns the item by value, with no allocation.
func fixed(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		SinkV = newValue(i)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "escape",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/escape/main.go",
	})
}
