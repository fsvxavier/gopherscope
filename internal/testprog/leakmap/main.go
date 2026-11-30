// File main.go holds the leakmap sample: the defective version grows a package-level map on every step, and the corrected one
// overwrites a fixed set of keys (PRJ-08 §3). Each entry is a 256 KiB array, so the map value is allocated inside the map assignment,
// which is the frame the map_growth subtype reads.

package leakmap

import (
	"context"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// block is the value stored in the maps: a 256 KiB array, copied in on each step.
var block [256 << 10]byte

// cache is the retained state of the defective version. It is never trimmed, so its inuse_space grows for the whole window.
var cache = map[int][256 << 10]byte{}

// bounded is the state of the corrected version: four keys, overwritten in turn, so the map stops growing after the first four steps.
var bounded = map[int][256 << 10]byte{}

// step is the period between two entries; 10 ms gives about 100 entries in a 1,5 s window (about 25 MiB of growth).
const step = 10 * time.Millisecond

// run is the defective version: each step adds an entry that nothing removes.
func run(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		cache[i] = block // gopherscope:expect mem.leak
		time.Sleep(step)
	}
}

// fixed is the corrected version: the same steps write to four keys only, so the map does not grow.
func fixed(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		bounded[i%4] = block
		time.Sleep(step)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "leakmap",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/leakmap/main.go",
	})
}
