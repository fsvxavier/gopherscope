// File main.go holds the problem-rt-sched-latency example (ADR-0021 item 2, RFC-0008 §5 R2, RFC-0016 §3): 64 goroutines of CPU work
// compete for two processors, so each waits for its turn for a long time. The corrected version runs one worker less than processors.

// Command problem-rt-sched-latency starts 64 goroutines of CPU work on GOMAXPROCS 2, runs one session of the library on them (the trace of
// two seconds) and prints the findings. With -fixed it runs the corrected version, with GOMAXPROCS-1 workers. With -record it writes report.json and
// report.html into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// procs is the GOMAXPROCS of the example, the same on every machine (RFC-0008 §10.1, the cobaia oversub of internal/testprog).
const procs = 2

// sink keeps the result of the work so that the compiler cannot drop it.
var sink uint64

// churn is the CPU work of one goroutine: it runs until ctx ends and never blocks, so it is runnable every time it loses its processor.
func churn(ctx context.Context) {
	var s uint64 = 1
	for ctx.Err() == nil {
		for i := 0; i < 1<<14; i++ {
			s = s*6364136223846793005 + 1442695040888963407
		}
		atomic.StoreUint64(&sink, s)
	}
}

// defect is the version with the problem: 64 goroutines compete for two processors, so each waits for its turn many times. The marked
// line starts them. GOMAXPROCS is put back when the load ends.
func defect(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() { // the 64 goroutines compete for the processors
			defer wg.Done()
			churn(ctx)
		}()
	}
	wg.Wait()
}

// corrected is the version without the problem: a pool of GOMAXPROCS-1 workers, so one processor stays free for the goroutines of the
// session and of the runtime (RFC-0008 §10.1, BE-F5-013 ramo A). GOMAXPROCS is put back when the load ends.
func corrected(ctx context.Context) {
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var wg sync.WaitGroup
	for i := 0; i < procs-1; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			churn(ctx)
		}()
	}
	wg.Wait()
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The load ends with the
// window, and the session waits for it, so the test and the program end with no goroutine of the load left. The test of the example calls
// it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := defect
	if fixed {
		work = corrected
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(ctx)
	}()
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:        "problem-rt-sched-latency",
		TraceWindow: 2 * time.Second,
		Kinds:       []report.Kind{report.KindTrace},
	})
	cancel()
	<-done
	return r, err
}

func main() {
	fixed := flag.Bool("fixed", false, "run the corrected version")
	record := flag.String("record", "", "write report.json and report.html into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*fixed, *lang)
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
	for _, f := range r.Findings {
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
