// File main.go holds the jsonheavy sample: a planted serialization loop that the harness profiles live, and its corrected version
// (RFC-0004 §9 T2; PRJ-08 §3).

package jsonheavy

import (
	"context"
	"encoding/json"
	"runtime"
	"sort"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// record is one item of the payload: a few fields, so that the encoder, not the data, is the cost.
type record struct {
	ID    int
	Name  string
	Tags  []string
	Score []float64
}

// payload is the structure the sample encodes. It is built once, when the package loads, so the window measures only the encoding.
var payload = build()

// build returns 512 records of the same shape.
func build() []record {
	out := make([]record, 512)
	for i := range out {
		out[i] = record{ID: i, Name: "item", Tags: []string{"a", "b", "c"}, Score: []float64{1.5, 2.5, 3.5, 4.5}}
	}
	return out
}

// sink keeps the lengths alive, so that the compiler cannot drop the encoding.
var sink int

// run is the defective version: each round encodes the whole payload again. The marked line is the call that the analysis must point to.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		b, _ := json.Marshal(payload) // gopherscope:expect cpu.serialization
		sink += len(b)
	}
	runtime.KeepAlive(sink)
}

// fixed is the corrected version: it encodes the payload once and keeps the bytes, then keeps the window busy with spin, so the
// negative check of the test runs over a profile that is evaluated and not idle.
func fixed(ctx context.Context) {
	b, _ := json.Marshal(payload)
	sink += len(b)
	runtime.KeepAlive(sink)
	spin(ctx)
}

// spin keeps the window busy with work that is not the defect: it sorts a slice that is already sorted, so the time goes to the sort
// package, which no category rule charges.
func spin(ctx context.Context) {
	data := make([]int, 1<<14)
	for ctx.Err() == nil {
		sort.Ints(data)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "jsonheavy",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/jsonheavy/main.go",
	})
}
