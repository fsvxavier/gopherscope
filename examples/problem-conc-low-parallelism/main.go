// File main.go holds the problem-conc-low-parallelism example (ADR-0021 item 2, RFC-0008 §5 R3, RFC-0016 §3): sixteen workers that queue
// on one global mutex, so the processors stay mostly idle. The corrected version gives each worker its own lock and runs with -fixed.

// Command problem-conc-low-parallelism starts sixteen workers that take one global lock for each step, runs one trace session of the
// library on it and prints the findings. With -fixed it runs the corrected version. With -record it writes report.json and report.html
// into the directory given (RFC-0016 §5 R5).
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

// procs is the GOMAXPROCS of the example and the number of workers, the same on every machine. With sixteen the defect uses about 0.13 of
// the processors and the corrected one about 1 (internal/testprog/serial, RFC-0008 §10.1).
const procs = 16

// sink keeps the result of the work so that the compiler cannot drop it.
var sink uint64

// spin is the work of one step, about the same on every run: a fixed count of multiplications.
func spin() uint64 {
	var s uint64 = 1
	for i := 0; i < 1<<12; i++ {
		s = s*6364136223846793005 + 1442695040888963407
	}
	return s
}

// defect is the version with the problem: each worker takes the global lock before the work, so only one worker runs at a time. The
// marked line is the lock that the report must name.
func defect(ctx context.Context) {
	var global sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < procs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				work(&global)
			}
		}()
	}
	wg.Wait()
}

// work takes mu, does one step of the work and releases mu. The lock is the one the report names.
func work(mu *sync.Mutex) {
	mu.Lock() // gopherscope:expect conc.low_parallelism
	atomic.StoreUint64(&sink, spin())
	mu.Unlock()
}

// corrected is the version without the problem: each worker has its own lock, so the steps of different workers do not wait for each other.
func corrected(ctx context.Context) {
	var wg sync.WaitGroup
	for w := 0; w < procs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var own sync.Mutex
			for ctx.Err() == nil {
				work(&own)
			}
		}()
	}
	wg.Wait()
}

// scenario runs one trace session of two seconds, with the defect or the corrected version, and returns its report. GOMAXPROCS is fixed
// before the trace starts and put back after the load ends, so the trace reads the same value on every run. The test of the example calls
// it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	load := defect
	if fixed {
		load = corrected
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		load(ctx)
	}()
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:        "problem-conc-low-parallelism",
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
