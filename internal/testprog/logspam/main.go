// File main.go holds the logspam sample: a planted log loop that the harness profiles live, and its corrected version (RFC-0004 §9
// T5; PRJ-08 §3). The arguments are strings and integers only, so the cost is the logger, not reflection (RFC-0004 §5 R2).

package logspam

import (
	"context"
	"io"
	"log/slog"
	"runtime"
	"sort"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// batch is the number of lines the defective version writes before it checks the window again.
const batch = 1 << 10

// logger writes to io.Discard: the handler still formats each line, which is the cost the sample plants.
var logger = slog.New(slog.NewTextHandler(io.Discard, nil))

// run is the defective version: each round writes a batch of lines, one per item. The marked line is the call that the analysis must point to.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		for i := 0; i < batch; i++ {
			logger.Info("item", "i", i) // gopherscope:expect cpu.logging
		}
	}
	runtime.KeepAlive(logger)
}

// fixed is the corrected version: it writes one line and keeps the same CPU work as the defective run without the logging, so the
// negative check runs over an evaluated profile (see spin in jsonheavy).
func fixed(ctx context.Context) {
	logger.Info("start")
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
		Name:   "logspam",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/logspam/main.go",
	})
}
