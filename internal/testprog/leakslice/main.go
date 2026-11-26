// File main.go holds the leakslice sample: the defective version keeps a 16-byte subslice of each 256 KiB array, so every array
// stays alive; the corrected one copies the 16 bytes and lets the array go (PRJ-08 §3; Arch/Runbooks/Backend/mem-leak.md §5).

package leakslice

import (
	"context"
	"slices"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// kept holds the subslices of the defective version: each one pins its whole array.
var kept [][]byte

// keptCopies holds the copies of the corrected version: 16 bytes each, with no array behind them.
var keptCopies [][]byte

// step is the period between two arrays, the same as leakmap (10 ms).
const step = 10 * time.Millisecond

// run is the defective version: the subslice keeps the 256 KiB array alive.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		buf := make([]byte, 256<<10) // gopherscope:expect mem.leak
		kept = append(kept, buf[:16])
		time.Sleep(step)
	}
}

// fixed is the corrected version: it keeps a copy of the 16 bytes, so the array is not retained.
func fixed(ctx context.Context) {
	for ctx.Err() == nil {
		buf := make([]byte, 256<<10)
		keptCopies = append(keptCopies, slices.Clone(buf[:16]))
		time.Sleep(step)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "leakslice",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/leakslice/main.go",
	})
}
