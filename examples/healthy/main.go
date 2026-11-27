// File main.go holds the healthy example (ADR-0021 item 1, RFC-0016 §3): a service without a planted defect, under a steady synthetic
// load, whose report must have no finding. The load is paced by a sleep, so the CPU is idle between the requests.

// Command healthy runs one session of the GopherScope library on a service with no defect and prints the findings. The expected output
// is no finding at all. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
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

// serve runs the requests of the service until ctx ends, about one per millisecond, and sleeps in between. It sleeps rather than selecting on a
// ticker: a goroutine parked in a select is charged to the block profile as conc.channel_block (RFC-0006 §5 R5), and a sleep is not.
func serve(ctx context.Context) {
	buf := make([]uint64, 1<<10)
	for ctx.Err() == nil {
		_ = request(buf)
		time.Sleep(time.Millisecond)
	}
}

// scenario runs one session of two seconds on the service and returns its report. The test of the example calls it too. The heap
// profile is taken twice, 1 s apart, so mem.leak compares two portraits and does not list retainers (RFC-0005 §6).
func scenario(lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serve(ctx)
	return s.Run(context.Background(), collector.Recipe{
		Name:    "healthy",
		Window:  2 * time.Second,
		Kinds:   []report.Kind{report.KindCPU, report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindBlock, report.KindMutex},
		Pair:    []report.Kind{report.KindHeap},
		PairGap: time.Second,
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
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
