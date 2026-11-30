// File main.go holds the bytesconv sample: the defective version converts a 4 KiB []byte to string on every round, and each conversion
// copies the bytes into a new object; the corrected version compares the bytes with bytes.Equal and copies nothing (PRJ-08 §3).

package bytesconv

import (
	"bytes"
	"context"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// payload is the data of every round, and want is what it is compared with.
var (
	payload = bytes.Repeat([]byte("gopherscope "), 4<<10/len("gopherscope ")+1)[:4<<10]
	want    = bytes.Clone(payload)
)

// Sink and Same keep the last result alive, so the compiler cannot drop the conversion; each holds one round at most.
var (
	Sink string
	Same bool
)

// run is the defective version: each round converts the payload to a string, which allocates a copy of it.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		Sink = string(payload) // gopherscope:expect mem.alloc_churn
	}
}

// fixed is the corrected version: each round compares the bytes in place, so it allocates nothing.
func fixed(ctx context.Context) {
	for ctx.Err() == nil {
		Same = bytes.Equal(payload, want)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "bytesconv",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/bytesconv/main.go",
	})
}
