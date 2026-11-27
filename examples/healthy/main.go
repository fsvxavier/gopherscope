// File main.go holds the healthy example (ADR-0021 item 1, RFC-0016 §3): a service without a planted defect, under a steady synthetic
// load, whose report must have no finding. The load is paced by a ticker, so the CPU is idle between the requests.

// Command healthy runs one session of the GopherScope library on a service with no defect and prints the findings. The expected output
// is no finding at all. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// request is the work of one synthetic request: a short bounded loop over a buffer that is allocated once.
func request(buf []uint64) uint64 {
	var sum uint64
	for i := range buf {
		buf[i] = buf[i]*6364136223846793005 + 1442695040888963407
		sum += buf[i]
	}
	return sum
}

// serve runs the requests of the service until ctx ends, one per millisecond, and waits in between.
func serve(ctx context.Context) {
	buf := make([]uint64, 1<<10)
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_ = request(buf)
		}
	}
}

// scenario runs one session of two seconds on the service and returns its report. The test of the example calls it too. The recipe has
// no heap profile: with one heap snapshot, mem.leak lists the largest retainers as an info finding (RFC-0005 §6), so a heap snapshot
// would give this healthy service a finding it does not have. The lacuna is registered in the delivery.
func scenario(lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serve(ctx)
	return s.Run(context.Background(), collector.Recipe{
		Name:   "healthy",
		Window: 2 * time.Second,
		Kinds:  []report.Kind{report.KindCPU, report.KindAllocs, report.KindGoroutine, report.KindBlock, report.KindMutex},
	})
}

func main() {
	record := flag.String("record", "", "write report.json into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*lang)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *record != "" {
		if err := exampletest.Record(*record, r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(r.Findings) == 0 {
		fmt.Println("no findings")
	}
	for _, f := range r.Findings {
		fmt.Printf("%s %s %s:%d\n", f.Code, f.Location.Function, filepath.Base(f.Location.File), f.Location.Line)
	}
}
